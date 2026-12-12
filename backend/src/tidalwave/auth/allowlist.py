from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime

from sqlalchemy import delete, func, select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import AllowlistEntry


@dataclass(frozen=True, slots=True)
class Entry:
    email: str
    fixed: bool
    added_at: datetime | None
    ignored: bool = False


class AlreadyListed(Exception):
    pass


class FixedEntry(Exception):
    pass


async def runtime_emails(session: AsyncSession) -> list[str]:
    return list((await session.execute(select(AllowlistEntry.email))).scalars())


async def entries(session: AsyncSession, env: list[str], ignored: list[str]) -> list[Entry]:
    fixed = {
        **{value.lower(): Entry(value, True, None, ignored=True) for value in ignored},
        **{email.lower(): Entry(email, True, None) for email in env},
    }
    rows = (await session.execute(select(AllowlistEntry))).scalars()
    added = {
        row.email.lower(): Entry(row.email, False, row.created_at)
        for row in rows
        if row.email.lower() not in fixed
    }
    return sorted([*fixed.values(), *added.values()], key=lambda e: e.email.lower())


async def add(session: AsyncSession, env: list[str], email: str) -> Entry:
    key = email.lower()
    taken = await session.scalar(
        select(AllowlistEntry.id).where(func.lower(AllowlistEntry.email) == key)
    )
    if taken is not None or key in {value.lower() for value in env}:
        raise AlreadyListed(email)
    row = AllowlistEntry(email=email)
    session.add(row)
    await session.flush()
    await session.refresh(row)
    return Entry(row.email, False, row.created_at)


async def remove(session: AsyncSession, env: list[str], email: str) -> bool:
    key = email.lower()
    if key in {value.lower() for value in env}:
        raise FixedEntry(email)
    removed = await session.scalar(
        delete(AllowlistEntry)
        .where(func.lower(AllowlistEntry.email) == key)
        .returning(AllowlistEntry.id)
    )
    return removed is not None
