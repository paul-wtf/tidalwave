"""The part of the ListenBrainz API that scrobblers (TidaLuna's plugin, Pano
Scrobbler) need to send listens here instead of to listenbrainz.org."""

from __future__ import annotations

import json

from fastapi import APIRouter, Depends, Header, Query, Request
from fastapi.responses import JSONResponse
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.deps import get_session
from tidalwave.scrobble.now_playing import clear_if_playing, set_playing
from tidalwave.scrobble.submissions import SubmissionError, parse_submission, store_listens
from tidalwave.scrobble.tokens import authenticate, mark_used, token_from_request

router = APIRouter(prefix="/listenbrainz/1", tags=["listenbrainz"])


def _error(status: int, message: str) -> JSONResponse:
    return JSONResponse({"code": status, "error": message}, status_code=status)


@router.get("/validate-token")
async def validate_token(
    authorization: str | None = Header(default=None),
    token: str | None = Query(default=None),
    session: AsyncSession = Depends(get_session),
) -> dict:
    found = await authenticate(session, token_from_request(authorization, token))
    if found is None:
        return {"code": 200, "message": "Token invalid.", "valid": False}
    return {"code": 200, "message": "Token valid.", "valid": True,
            "user_name": found[0].lastfm_username}


@router.post("/submit-listens", response_model=None)
async def submit_listens(
    request: Request,
    authorization: str | None = Header(default=None),
    token: str | None = Query(default=None),
    session: AsyncSession = Depends(get_session),
) -> dict | JSONResponse:
    found = await authenticate(session, token_from_request(authorization, token))
    if found is None:
        return _error(401, "Invalid authorization token.")
    user, scrobble_token = found
    try:
        submission = parse_submission(json.loads(await request.body()))
    except (ValueError, UnicodeDecodeError) as e:
        message = str(e) if isinstance(e, SubmissionError) else "Invalid JSON document submitted."
        return _error(400, message)
    if submission.listen_type == "playing_now":
        await set_playing(session, user.id, submission.listens[0])
        await mark_used(session, scrobble_token.id)
    else:
        await store_listens(session, user.id, scrobble_token.id, submission.listens)
        await clear_if_playing(session, user.id, submission.listens)
    return {"status": "ok"}
