from __future__ import annotations

from collections.abc import Mapping, Sequence

from sqlalchemy import and_, func, or_, select
from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.enrich.bookkeeping import was_asked, with_source
from tidalwave.enrich.sources import CoverSource, ask_each
from tidalwave.models.db import AlbumArt, Listen
from tidalwave.models.domain import AlbumInfo

_Album = tuple[str, str | None, str]


async def fill_missing_covers(
    session: AsyncSession,
    sources: Sequence[CoverSource],
    *,
    budgets: Mapping[str, int] | None = None,
) -> int:
    """Look up covers for listened albums that have none, asking the sources in
    order, each at most once per album. A hit fills the cover and, where they are
    still empty, the album's MusicBrainz release id and track count. Returns the
    number of answers written."""
    budgets = budgets or {}
    written = 0
    for source in sources:
        albums = await _without_cover(session, source.name, budgets.get(source.name))

        async def record(item: _Album, info: AlbumInfo | None, name: str = source.name) -> None:
            nonlocal written
            await _remember(session, item, name, info or AlbumInfo())
            written += 1

        async def ask(item: _Album, source: CoverSource = source) -> AlbumInfo | None:
            return await source.album_cover(*item)

        await ask_each(source.name, albums, ask, record)
    return written


async def _without_cover(session: AsyncSession, source: str, limit: int | None) -> list[_Album]:
    stmt = (
        select(Listen.artist, func.mode().within_group(Listen.artist_raw), Listen.album)
        .outerjoin(
            AlbumArt, and_(AlbumArt.artist == Listen.artist, AlbumArt.album == Listen.album)
        )
        .where(
            Listen.album.is_not(None),
            or_(
                AlbumArt.id.is_(None),
                and_(AlbumArt.image_url.is_(None), ~was_asked(AlbumArt.sources_asked, source)),
            ),
        )
        .group_by(Listen.artist, Listen.album)
        .order_by(func.count().desc(), func.random())
    )
    if limit is not None:
        stmt = stmt.limit(limit)
    return [(artist, raw, album) for artist, raw, album in (await session.execute(stmt)).all()]


async def _remember(session: AsyncSession, item: _Album, source: str, info: AlbumInfo) -> None:
    artist, _, album = item
    stmt = pg_insert(AlbumArt).values(
        artist=artist,
        album=album,
        image_url=info.image_url,
        mbid=info.mbid,
        track_count=info.track_count,
        sources_asked=[source],
    )
    await session.execute(
        stmt.on_conflict_do_update(
            constraint="uq_album_art",
            set_={
                "image_url": func.coalesce(AlbumArt.image_url, stmt.excluded.image_url),
                "mbid": func.coalesce(AlbumArt.mbid, stmt.excluded.mbid),
                "track_count": func.coalesce(AlbumArt.track_count, stmt.excluded.track_count),
                "sources_asked": with_source(AlbumArt.sources_asked, source),
            },
        )
    )
