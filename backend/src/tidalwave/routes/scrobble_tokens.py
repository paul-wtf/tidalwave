from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException, Response
from pydantic import BaseModel, Field, field_validator
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.auth.session import current_user
from tidalwave.deps import get_session
from tidalwave.models.db import ScrobbleToken, User
from tidalwave.scrobble.tokens import create_token, delete_token, list_tokens

router = APIRouter(prefix="/auth/scrobble-tokens", tags=["scrobbling"])


class TokenCreate(BaseModel):
    label: str | None = Field(default=None, max_length=40)

    @field_validator("label")
    @classmethod
    def _blank_is_none(cls, value: str | None) -> str | None:
        return (value or "").strip() or None


def _payload(row: ScrobbleToken) -> dict:
    return {
        "id": row.id,
        "label": row.label,
        "created_at": row.created_at.isoformat(),
        "last_used_at": row.last_used_at.isoformat() if row.last_used_at else None,
    }


@router.get("")
async def tokens(
    user: User = Depends(current_user), session: AsyncSession = Depends(get_session)
) -> list[dict]:
    return [_payload(row) for row in await list_tokens(session, user.id)]


@router.post("", status_code=201)
async def new_token(
    body: TokenCreate,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    row, token = await create_token(session, user.id, body.label)
    return {**_payload(row), "token": token}


@router.delete("/{token_id}", status_code=204)
async def revoke_token(
    token_id: int,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> Response:
    if not await delete_token(session, user.id, token_id):
        raise HTTPException(status_code=404, detail="No such token")
    return Response(status_code=204)
