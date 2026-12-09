from __future__ import annotations

import hashlib
import uuid
from typing import Any, cast

from sqlalchemy import delete, func, select, update
from sqlalchemy.engine import CursorResult
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import ScrobbleToken, User


def _hash(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


def token_from_request(authorization: str | None, query_token: str | None) -> str | None:
    """The token from ``Authorization: Token <t>`` in any case, or from ``?token=``."""
    if authorization:
        scheme, _, value = authorization.strip().partition(" ")
        if scheme.lower() == "token" and value.strip():
            return value.strip()
        return None
    return query_token or None


async def create_token(
    session: AsyncSession, user_id: int, label: str | None
) -> tuple[ScrobbleToken, str]:
    token = str(uuid.uuid4())
    row = ScrobbleToken(user_id=user_id, label=label, token_hash=_hash(token))
    session.add(row)
    await session.flush()
    await session.refresh(row)
    return row, token


async def list_tokens(session: AsyncSession, user_id: int) -> list[ScrobbleToken]:
    stmt = (
        select(ScrobbleToken)
        .where(ScrobbleToken.user_id == user_id)
        .order_by(ScrobbleToken.created_at.desc(), ScrobbleToken.id.desc())
    )
    return list((await session.execute(stmt)).scalars().all())


async def delete_token(session: AsyncSession, user_id: int, token_id: int) -> bool:
    result = cast(
        "CursorResult[Any]",
        await session.execute(
            delete(ScrobbleToken).where(
                ScrobbleToken.id == token_id, ScrobbleToken.user_id == user_id
            )
        ),
    )
    return bool(result.rowcount)


async def mark_used(session: AsyncSession, token_id: int) -> None:
    await session.execute(
        update(ScrobbleToken).where(ScrobbleToken.id == token_id).values(last_used_at=func.now())
    )


async def authenticate(
    session: AsyncSession, raw: str | None
) -> tuple[User, ScrobbleToken] | None:
    if not raw:
        return None
    row = (
        await session.execute(
            select(User, ScrobbleToken)
            .join(ScrobbleToken, ScrobbleToken.user_id == User.id)
            .where(ScrobbleToken.token_hash == _hash(raw))
        )
    ).first()
    return (row[0], row[1]) if row is not None else None
