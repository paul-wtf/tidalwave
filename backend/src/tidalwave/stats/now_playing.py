from __future__ import annotations

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import AlbumArt
from tidalwave.scrobble.now_playing import current


async def now_playing(session: AsyncSession, user_id: int) -> dict | None:
    """What a scrobbler last reported as playing."""
    reported = await current(session, user_id)
    if reported is None:
        return None
    image_url = None
    if reported.album is not None:
        image_url = await session.scalar(
            select(AlbumArt.image_url).where(
                AlbumArt.artist == reported.artist, AlbumArt.album == reported.album
            )
        )
    return {
        "track": reported.track,
        "artist": reported.artist,
        "album": reported.album,
        "image_url": image_url,
    }
