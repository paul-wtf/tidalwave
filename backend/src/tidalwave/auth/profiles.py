from __future__ import annotations

import re

from sqlalchemy import exists, func, select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import Import, Listen, ScrobbleToken, Share, User

NAME = re.compile(r"[A-Za-z0-9_.-]{2,30}")
FALLBACK_NAME = "listener"


class NameTaken(Exception):
    pass


class TidalIdInUse(Exception):
    pass


def valid_name(name: str) -> bool:
    return NAME.fullmatch(name) is not None


def suggest_name(first_name: str | None) -> str:
    cleaned = re.sub(r"[^A-Za-z0-9_.-]", "", re.sub(r"\s+", "_", (first_name or "").strip()))
    if not cleaned:
        return FALLBACK_NAME
    return cleaned[:30].ljust(2, "_")


async def _name_taken(session: AsyncSession, name: str, *, besides: int | None = None) -> bool:
    stmt = select(User.id).where(func.lower(User.username) == name.lower())
    if besides is not None:
        stmt = stmt.where(User.id != besides)
    return await session.scalar(stmt) is not None


async def create_profile(
    session: AsyncSession, *, username: str, tidal_user_id: str | None
) -> User:
    if not valid_name(username):
        raise ValueError(username)
    if await _name_taken(session, username):
        raise NameTaken(username)
    is_first = await session.scalar(select(func.count()).select_from(User)) == 0
    user = User(username=username, tidal_user_id=tidal_user_id, is_admin=is_first)
    session.add(user)
    await session.flush()
    return user


async def profile_for_tidal_id(session: AsyncSession, tidal_user_id: str) -> User | None:
    return await session.scalar(select(User).where(User.tidal_user_id == tidal_user_id))


async def rename(session: AsyncSession, user: User, name: str) -> None:
    if not valid_name(name):
        raise ValueError(name)
    if await _name_taken(session, name, besides=user.id):
        raise NameTaken(name)
    user.username = name
    await session.flush()


async def is_empty(session: AsyncSession, user_id: int) -> bool:
    owned = [
        exists().where(model.user_id == user_id)
        for model in (Listen, ScrobbleToken, Share, Import)
    ]
    return not any([await session.scalar(select(check)) for check in owned])


async def attach_tidal(session: AsyncSession, user: User, tidal_user_id: str) -> None:
    """Put the Tidal id on this profile. A profile that already holds it gives it
    up only while empty, and is then deleted."""
    if user.tidal_user_id == tidal_user_id:
        return
    holder = await profile_for_tidal_id(session, tidal_user_id)
    if holder is not None:
        if not await is_empty(session, holder.id):
            raise TidalIdInUse(tidal_user_id)
        await session.delete(holder)
        await session.flush()
    user.tidal_user_id = tidal_user_id
    await session.flush()
