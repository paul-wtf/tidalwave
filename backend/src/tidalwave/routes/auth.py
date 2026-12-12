from __future__ import annotations

import csv
import io
import json
import re
import secrets
from collections.abc import AsyncIterator
from datetime import UTC
from typing import Literal
from urllib.parse import urlencode
from zoneinfo import ZoneInfo

import httpx
from fastapi import APIRouter, Depends, HTTPException, Request, Response
from fastapi.responses import RedirectResponse, StreamingResponse
from pydantic import BaseModel
from sqlalchemy import select, text, tuple_
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.auth import flow
from tidalwave.auth.allowlist import runtime_emails
from tidalwave.auth.profiles import (
    NameTaken,
    TidalIdInUse,
    attach_tidal,
    create_profile,
    profile_for_tidal_id,
    rename,
    suggest_name,
)
from tidalwave.auth.registration import RegistrationDenied, ensure_allowed
from tidalwave.auth.service import delete_account
from tidalwave.auth.session import COOKIE_NAME, SessionCodec, current_user, optional_user
from tidalwave.models.db import AlbumMerge, ArtistMerge, Listen, TrackMerge, User
from tidalwave.config import Settings
from tidalwave.deps import get_session, get_settings, get_tidal_auth
from tidalwave.tidal.client import TidalAuth, TidalAuthError, new_pkce
from tidalwave.reports.discord import WebhookFailed, mask, post, valid_webhook
from tidalwave.reports.weekly import connected_embed

router = APIRouter(prefix="/auth", tags=["auth"])


def _set_cookie(
    resp: Response, name: str, value: str, settings: Settings, max_age: int | None = None
) -> None:
    resp.set_cookie(
        name, value, max_age=max_age, httponly=True, samesite="lax",
        secure=settings.public_base_url.startswith("https"),
    )


def _redirect_uri(settings: Settings) -> str:
    return f"{settings.public_base_url}/auth/tidal/callback"


def _signed_in(resp: Response, user: User, settings: Settings) -> None:
    _set_cookie(resp, COOKIE_NAME, SessionCodec(settings.session_secret).encode(user.id), settings)


def _login_error(code: str, **extra: str) -> RedirectResponse:
    resp = RedirectResponse("/?" + urlencode({"login_error": code, **extra}), status_code=307)
    resp.delete_cookie(flow.FLOW_COOKIE)
    return resp


@router.get("/login")
async def login(
    intent: flow.Intent = "signin",
    user: User | None = Depends(optional_user),
    tidal: TidalAuth = Depends(get_tidal_auth),
    settings: Settings = Depends(get_settings),
) -> RedirectResponse:
    if intent == "attach" and user is None:
        raise HTTPException(status_code=401, detail="Not authenticated")
    state = secrets.token_urlsafe(24)
    verifier, challenge = new_pkce()
    resp = RedirectResponse(
        tidal.authorize_url(redirect_uri=_redirect_uri(settings), state=state, challenge=challenge),
        status_code=307,
    )
    _set_cookie(
        resp, flow.FLOW_COOKIE,
        flow.FlowCodec(settings.session_secret).encode_flow(state, verifier, intent),
        settings, max_age=flow.FLOW_MAX_AGE,
    )
    return resp


@router.get("/tidal/callback")
async def tidal_callback(
    request: Request,
    code: str | None = None,
    state: str | None = None,
    error: str | None = None,
    user: User | None = Depends(optional_user),
    tidal: TidalAuth = Depends(get_tidal_auth),
    session: AsyncSession = Depends(get_session),
    settings: Settings = Depends(get_settings),
) -> RedirectResponse:
    codec = flow.FlowCodec(settings.session_secret)
    started = codec.decode_flow(request.cookies.get(flow.FLOW_COOKIE))
    if error is not None:
        return _login_error("denied")
    if started is None or not code or state != started.get("state"):
        return _login_error("expired")
    try:
        token = await tidal.exchange(
            code=code, verifier=started["verifier"], redirect_uri=_redirect_uri(settings)
        )
        identity = await tidal.identity(token)
    except (TidalAuthError, httpx.HTTPError):
        return _login_error("tidal")

    if started.get("intent") == "attach":
        if user is None:
            return _login_error("expired")
        try:
            await attach_tidal(session, user, identity.id)
        except TidalIdInUse:
            return _login_error("in_use")
        resp = RedirectResponse("/", status_code=307)
        resp.delete_cookie(flow.FLOW_COOKIE)
        return resp

    known = await profile_for_tidal_id(session, identity.id)
    resp = RedirectResponse("/", status_code=307)
    resp.delete_cookie(flow.FLOW_COOKIE)
    if known is not None:
        resp.delete_cookie(flow.PENDING_COOKIE)
        _signed_in(resp, known, settings)
        return resp
    allowlist = [*settings.registration_allowlist, *await runtime_emails(session)]
    try:
        ensure_allowed(
            identity.email, identity.email_verified,
            mode=settings.registration_mode, allowlist=allowlist,
        )
    except RegistrationDenied:
        return _login_error("not_allowed", tidal_id=identity.id)
    _set_cookie(
        resp, flow.PENDING_COOKIE, codec.encode_pending(identity.id, identity.first_name),
        settings, max_age=flow.PENDING_MAX_AGE,
    )
    return resp


def _pending(request: Request, settings: Settings) -> dict:
    pending = flow.FlowCodec(settings.session_secret).decode_pending(
        request.cookies.get(flow.PENDING_COOKIE)
    )
    if pending is None or not pending.get("tidal_user_id"):
        raise HTTPException(status_code=404, detail="No sign-in waiting for a name")
    return pending


@router.get("/pending")
async def pending_sign_in(request: Request, settings: Settings = Depends(get_settings)) -> dict:
    pending = _pending(request, settings)
    return {
        "suggested_name": suggest_name(pending.get("first_name")),
        "tidal_user_id": pending["tidal_user_id"],
    }


class NameBody(BaseModel):
    username: str


@router.post("/register", status_code=201)
async def register(
    body: NameBody,
    request: Request,
    response: Response,
    session: AsyncSession = Depends(get_session),
    settings: Settings = Depends(get_settings),
) -> dict:
    tidal_user_id = _pending(request, settings)["tidal_user_id"]
    user = await profile_for_tidal_id(session, tidal_user_id)
    if user is None:
        try:
            user = await create_profile(
                session, username=body.username.strip(), tidal_user_id=tidal_user_id
            )
        except NameTaken as e:
            raise HTTPException(status_code=409, detail="That name is taken") from e
        except ValueError as e:
            raise HTTPException(status_code=422, detail="Not a valid name") from e
    response.delete_cookie(flow.PENDING_COOKIE)
    _signed_in(response, user, settings)
    return _me_payload(user)


@router.patch("/me/username")
async def rename_me(
    body: NameBody,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    try:
        await rename(session, user, body.username.strip())
    except NameTaken as e:
        raise HTTPException(status_code=409, detail="That name is taken") from e
    except ValueError as e:
        raise HTTPException(status_code=422, detail="Not a valid name") from e
    return _me_payload(user)


@router.post("/logout")
async def logout() -> Response:
    resp = Response(status_code=204)
    resp.delete_cookie(COOKIE_NAME)
    return resp


@router.get("/config")
async def config(settings: Settings = Depends(get_settings)) -> dict:
    """Settings the static frontend needs, readable without a session so that
    share views get them too."""
    return {"linkhop_url": settings.linkhop_url or None}


class MeUpdate(BaseModel):
    timezone: str


class WebhookUpdate(BaseModel):
    url: str


def _me_payload(user: User) -> dict:
    return {
        "username": user.username,
        "is_admin": user.is_admin,
        "timezone": user.timezone,
        "tidal_user_id": user.tidal_user_id,
        "weekly_report_webhook": (
            mask(user.discord_webhook_url) if user.discord_webhook_url else None
        ),
    }


@router.get("/me")
async def me(user: User = Depends(current_user)) -> dict:
    return _me_payload(user)


@router.patch("/me")
async def update_me(
    body: MeUpdate,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    try:
        ZoneInfo(body.timezone)
    except (KeyError, ValueError, OSError) as e:
        raise HTTPException(status_code=422, detail="Unknown timezone") from e
    known = await session.scalar(
        text("SELECT 1 FROM pg_timezone_names WHERE name = :tz"), {"tz": body.timezone}
    )
    if known is None:
        raise HTTPException(status_code=422, detail="Unknown timezone")
    user.timezone = body.timezone
    await session.flush()
    return _me_payload(user)


@router.put("/me/webhook")
async def set_webhook(
    body: WebhookUpdate,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    url = valid_webhook(body.url)
    if url is None:
        raise HTTPException(
            status_code=422, detail="Not a Discord webhook URL (https://discord.com/api/webhooks/…)"
        )
    user.discord_webhook_url = url
    await session.flush()
    return _me_payload(user)


@router.delete("/me/webhook")
async def clear_webhook(
    user: User = Depends(current_user), session: AsyncSession = Depends(get_session)
) -> dict:
    user.discord_webhook_url = None
    await session.flush()
    return _me_payload(user)


@router.post("/me/webhook/test", status_code=204)
async def test_webhook(
    request: Request,
    user: User = Depends(current_user),
    settings: Settings = Depends(get_settings),
) -> Response:
    if not user.discord_webhook_url:
        raise HTTPException(status_code=409, detail="No webhook saved")
    try:
        await post(
            request.app.state.http,
            user.discord_webhook_url,
            connected_embed(user, settings.public_base_url),
        )
    except WebhookFailed as e:
        raise HTTPException(status_code=502, detail=str(e)) from e
    return Response(status_code=204)


@router.delete("/me", status_code=204)
async def delete_me(
    user: User = Depends(current_user), session: AsyncSession = Depends(get_session)
) -> Response:
    await delete_account(session, user)
    resp = Response(status_code=204)
    resp.delete_cookie(COOKIE_NAME)
    return resp


EXPORT_BATCH = 5000
_EXPORT_FIELDS = (
    "played_at", "artist", "track", "album", "track_mbid", "artist_mbid", "album_mbid",
    "duration_sec", "artist_raw", "track_title_raw", "album_raw", "source", "loved",
)
_MERGE_FIELDS = ("variant", "canonical", "merged_at")
_SCOPED_MERGE_FIELDS = ("artist", "variant", "canonical", "merged_at")


async def _export_batches(session: AsyncSession, user_id: int) -> AsyncIterator[list[tuple]]:
    after: tuple | None = None
    while True:
        stmt = (
            select(
                Listen.played_at, Listen.artist, Listen.track_title, Listen.album,
                Listen.track_mbid, Listen.artist_mbid, Listen.album_mbid, Listen.duration_sec,
                Listen.artist_raw, Listen.track_title_raw, Listen.album_raw, Listen.source,
                Listen.loved, Listen.id,
            )
            .where(Listen.user_id == user_id)
            .order_by(Listen.played_at, Listen.id)
            .limit(EXPORT_BATCH)
        )
        if after is not None:
            stmt = stmt.where(tuple_(Listen.played_at, Listen.id) > tuple_(*after))
        rows = (await session.execute(stmt)).all()
        if not rows:
            return
        yield [(row[0].astimezone(UTC).isoformat(), *row[1:-1]) for row in rows]
        after = (rows[-1][0], rows[-1][-1])


async def _export_csv(session: AsyncSession, user_id: int) -> AsyncIterator[str]:
    buffer = io.StringIO()
    writer = csv.writer(buffer)
    writer.writerow(_EXPORT_FIELDS)
    yield buffer.getvalue()
    async for batch in _export_batches(session, user_id):
        buffer.seek(0)
        buffer.truncate()
        writer.writerows(batch)
        yield buffer.getvalue()


async def _merges(session: AsyncSession, user_id: int) -> list[tuple[str, str, str]]:
    rows = (await session.execute(
        select(ArtistMerge.variant, ArtistMerge.canonical, ArtistMerge.created_at)
        .where(ArtistMerge.user_id == user_id)
        .order_by(ArtistMerge.canonical, ArtistMerge.variant)
    )).all()
    return [(variant, canonical, at.astimezone(UTC).isoformat()) for variant, canonical, at in rows]


async def _scoped_merges(
    session: AsyncSession, model: type[AlbumMerge] | type[TrackMerge], user_id: int
) -> list[dict]:
    rows = (await session.execute(
        select(model.artist, model.variant, model.canonical, model.created_at)
        .where(model.user_id == user_id)
        .order_by(model.artist, model.canonical, model.variant)
    )).all()
    return [
        dict(zip(_SCOPED_MERGE_FIELDS, (a, v, c, at.astimezone(UTC).isoformat())))
        for a, v, c, at in rows
    ]


async def _export_json(session: AsyncSession, user_id: int) -> AsyncIterator[str]:
    yield '{"listens": ['
    separator = "\n"
    async for batch in _export_batches(session, user_id):
        yield separator + ",\n".join(
            json.dumps(dict(zip(_EXPORT_FIELDS, row)), ensure_ascii=False) for row in batch
        )
        separator = ",\n"
    merges = [dict(zip(_MERGE_FIELDS, row)) for row in await _merges(session, user_id)]
    album_merges = await _scoped_merges(session, AlbumMerge, user_id)
    track_merges = await _scoped_merges(session, TrackMerge, user_id)
    yield (
        f'\n], "merges": {json.dumps(merges, ensure_ascii=False)}, '
        f'"album_merges": {json.dumps(album_merges, ensure_ascii=False)}, '
        f'"track_merges": {json.dumps(track_merges, ensure_ascii=False)}}}\n'
    )


async def _export_merges_csv(session: AsyncSession, user_id: int) -> AsyncIterator[str]:
    buffer = io.StringIO()
    writer = csv.writer(buffer)
    writer.writerow(_MERGE_FIELDS)
    writer.writerows(await _merges(session, user_id))
    yield buffer.getvalue()


@router.get("/export")
async def export(
    format: Literal["csv", "json"],
    part: Literal["listens", "merges"] = "listens",
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> StreamingResponse:
    if part == "merges" and format != "csv":
        raise HTTPException(status_code=422, detail="The JSON export already holds the merges")
    name = re.sub(r"[^A-Za-z0-9_.-]", "_", user.username)
    if part == "merges":
        body, name = _export_merges_csv(session, user.id), f"{name}-merges"
    elif format == "csv":
        body = _export_csv(session, user.id)
    else:
        body = _export_json(session, user.id)
    return StreamingResponse(
        body,
        media_type="text/csv; charset=utf-8" if format == "csv" else "application/json",
        headers={"Content-Disposition": f'attachment; filename="tidalwave-{name}.{format}"'},
    )
