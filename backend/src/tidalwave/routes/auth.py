from __future__ import annotations

import csv
import io
import json
import re
from collections.abc import AsyncIterator
from datetime import UTC
import time
from typing import Literal
from urllib.parse import urlencode
from zoneinfo import ZoneInfo

from fastapi import APIRouter, BackgroundTasks, Depends, HTTPException, Request, Response
from fastapi.responses import RedirectResponse, StreamingResponse
from pydantic import BaseModel
from sqlalchemy import select, text, tuple_
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.auth.registration import RegistrationDenied
from tidalwave.auth.service import delete_account, upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec, current_user
from tidalwave.models.db import AlbumMerge, ArtistMerge, Listen, TrackMerge, User
from tidalwave.config import Settings
from tidalwave.deps import get_lastfm_availability, get_lastfm_client, get_session, get_settings
from tidalwave.ingest.poller import ingest_one_user, ingest_user_now
from tidalwave.ingest.repository import get_sync_state
from tidalwave.lastfm.availability import LastfmAvailability
from tidalwave.lastfm.client import LastfmClient, LastfmError
from tidalwave.reports.discord import WebhookFailed, mask, post, valid_webhook
from tidalwave.reports.weekly import connected_embed

router = APIRouter(prefix="/auth", tags=["auth"])


@router.get("/login")
async def login(settings: Settings = Depends(get_settings)) -> RedirectResponse:
    cb = f"{settings.public_base_url}/auth/callback"
    url = "https://www.last.fm/api/auth/?" + urlencode(
        {"api_key": settings.lastfm_api_key, "cb": cb}
    )
    return RedirectResponse(url)


@router.get("/callback")
async def callback(
    token: str,
    background: BackgroundTasks,
    request: Request,
    client: LastfmClient = Depends(get_lastfm_client),
    session: AsyncSession = Depends(get_session),
    settings: Settings = Depends(get_settings),
) -> RedirectResponse:
    try:
        username, session_key = await client.get_session(token)
    except LastfmError as e:
        raise HTTPException(status_code=400, detail=str(e)) from e

    try:
        user = await upsert_user_from_session(
            session, username, session_key,
            mode=settings.registration_mode, allowlist=settings.registration_allowlist,
        )
    except RegistrationDenied as e:
        raise HTTPException(status_code=403, detail="Registration not allowed") from e

    background.add_task(
        ingest_user_now, request.app.state.session_factory, client, user.id
    )

    codec = SessionCodec(settings.session_secret)
    resp = RedirectResponse("/", status_code=307)
    resp.set_cookie(
        COOKIE_NAME, codec.encode(user.id), httponly=True, samesite="lax",
        secure=settings.public_base_url.startswith("https"),
    )
    return resp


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


async def _me_payload(session: AsyncSession, user: User) -> dict:
    state = await get_sync_state(session, user.id)
    return {
        "username": user.lastfm_username,
        "is_admin": user.is_admin,
        "timezone": user.timezone,
        "disconnected": user.disconnected,
        "last_synced_at": state.last_synced_at.isoformat() if state and state.last_synced_at else None,
        "last_played_at": state.last_played_at.isoformat() if state and state.last_played_at else None,
        "weekly_report_webhook": (
            mask(user.discord_webhook_url) if user.discord_webhook_url else None
        ),
    }


_SYNC_COOLDOWN_SEC = 60.0
_last_manual_sync: dict[int, float] = {}


@router.post("/sync")
async def sync_now(
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
    client: LastfmClient = Depends(get_lastfm_client),
    lastfm: LastfmAvailability = Depends(get_lastfm_availability),
) -> dict:
    if user.disconnected:
        raise HTTPException(status_code=409, detail="Reconnect Last.fm before syncing")
    if not lastfm.available():
        return {**(await _me_payload(session, user)), "added": 0, "sync_status": "unavailable"}
    now = time.monotonic()
    last = _last_manual_sync.get(user.id)
    if last is not None and now - last < _SYNC_COOLDOWN_SEC:
        retry_after = max(1, int(_SYNC_COOLDOWN_SEC - (now - last)))
        raise HTTPException(
            status_code=429,
            detail="Please wait before syncing again",
            headers={"Retry-After": str(retry_after)},
        )
    _last_manual_sync[user.id] = now
    outcome = await ingest_one_user(session, client, user)
    await session.flush()
    if outcome == "unavailable":
        lastfm.mark_unavailable()
    added = outcome if isinstance(outcome, int) else 0
    status = "ok" if isinstance(outcome, int) else outcome
    return {**(await _me_payload(session, user)), "added": added, "sync_status": status}


@router.get("/me")
async def me(
    user: User = Depends(current_user), session: AsyncSession = Depends(get_session)
) -> dict:
    return await _me_payload(session, user)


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
    return await _me_payload(session, user)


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
    return await _me_payload(session, user)


@router.delete("/me/webhook")
async def clear_webhook(
    user: User = Depends(current_user), session: AsyncSession = Depends(get_session)
) -> dict:
    user.discord_webhook_url = None
    await session.flush()
    return await _me_payload(session, user)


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
    name = re.sub(r"[^A-Za-z0-9_.-]", "_", user.lastfm_username)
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
