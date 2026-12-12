from __future__ import annotations

from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import User


async def delete_account(session: AsyncSession, user: User) -> None:
    # Everything a user owns references users.id with ON DELETE CASCADE.
    await session.delete(user)
    await session.flush()
