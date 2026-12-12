from __future__ import annotations

from collections.abc import AsyncIterator
from functools import lru_cache

from fastapi import Depends, Request
from sqlalchemy.ext.asyncio import AsyncSession, async_sessionmaker

from tidalwave.config import Settings
from tidalwave.tidal.client import TidalAuth


@lru_cache
def get_settings() -> Settings:
    return Settings()


async def get_session(request: Request) -> AsyncIterator[AsyncSession]:
    factory = request.app.state.session_factory
    async with factory() as session:
        yield session
        await session.commit()


def get_session_factory(request: Request) -> async_sessionmaker[AsyncSession]:
    return request.app.state.session_factory


def get_tidal_auth(request: Request, settings: Settings = Depends(get_settings)) -> TidalAuth:
    return TidalAuth(
        request.app.state.http,
        client_id=settings.tidal_client_id,
        client_secret=settings.tidal_client_secret,
        auth_url=settings.tidal_auth_url,
        token_url=settings.tidal_token_url,
        api_url=settings.tidal_api_url,
    )