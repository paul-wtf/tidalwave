from __future__ import annotations

from collections.abc import Mapping, Sequence

from sqlalchemy import and_, case, func, or_, select
from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.enrich.bookkeeping import was_asked, with_source
from tidalwave.enrich.sources import GenreSource, ask_each
from tidalwave.models.db import ArtistTags, Listen


async def fill_missing_artist_tags(
    session: AsyncSession,
    sources: Sequence[GenreSource],
    *,
    budgets: Mapping[str, int] | None = None,
) -> int:
    """Look up genres for listened artists that have none, asking the sources in
    order, each at most once per artist. Returns the number of answers written."""
    budgets = budgets or {}
    written = 0
    for source in sources:
        artists = await _without_genres(session, source.name, budgets.get(source.name))

        async def record(artist: str, genres: list[str] | None, name: str = source.name) -> None:
            nonlocal written
            await _remember(session, artist, name, genres or [])
            written += 1

        await ask_each(source.name, artists, source.artist_genres, record)
    return written


async def _without_genres(session: AsyncSession, source: str, limit: int | None) -> list[str]:
    stmt = (
        select(Listen.artist)
        .outerjoin(ArtistTags, ArtistTags.artist == Listen.artist)
        .where(
            or_(
                ArtistTags.id.is_(None),
                and_(
                    func.cardinality(ArtistTags.tags) == 0,
                    ~was_asked(ArtistTags.sources_asked, source),
                ),
            )
        )
        .group_by(Listen.artist)
        .order_by(func.count().desc(), func.random())
    )
    if limit is not None:
        stmt = stmt.limit(limit)
    return list((await session.execute(stmt)).scalars().all())


async def _remember(session: AsyncSession, artist: str, source: str, genres: list[str]) -> None:
    stmt = pg_insert(ArtistTags).values(artist=artist, tags=genres, sources_asked=[source])
    await session.execute(
        stmt.on_conflict_do_update(
            constraint="uq_artist_tags",
            set_={
                "tags": case(
                    (func.cardinality(ArtistTags.tags) > 0, ArtistTags.tags),
                    else_=stmt.excluded.tags,
                ),
                "sources_asked": with_source(ArtistTags.sources_asked, source),
            },
        )
    )
