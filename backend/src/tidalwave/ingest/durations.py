from __future__ import annotations

import logging
from collections.abc import Mapping, Sequence
from typing import Any, cast

from sqlalchemy import and_, func, or_, select, update
from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.engine import CursorResult
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.enrich.bookkeeping import was_asked, with_source
from tidalwave.enrich.matching import Wanted, wanted_for
from tidalwave.enrich.sources import LengthSource, ask_each
from tidalwave.models.db import Listen, TrackDuration

log = logging.getLogger(__name__)


async def fill_missing_durations(
    session: AsyncSession,
    sources: Sequence[LengthSource],
    *,
    budgets: Mapping[str, int] | None = None,
    user_id: int | None = None,
) -> int:
    """Resolve track lengths for listens that have none, asking the sources in
    order. A source is asked about a track at most once; ``budgets`` caps how
    many tracks each source (by name) is asked about in this call. Returns the
    number of listen rows that got a length."""
    budgets = budgets or {}
    updated = await apply_known_durations(session, user_id=user_id)
    for source in sources:
        wanted = await _unresolved(session, source.name, budgets.get(source.name), user_id)

        async def record(item: Wanted, length: int | None, name: str = source.name) -> None:
            await _remember(session, item, name, length)

        await ask_each(source.name, wanted, source.track_length, record)
        updated += await apply_known_durations(session, user_id=user_id)
    return updated


async def apply_known_durations(session: AsyncSession, *, user_id: int | None = None) -> int:
    stmt = (
        update(Listen)
        .where(
            Listen.duration_sec.is_(None),
            TrackDuration.artist == Listen.artist,
            TrackDuration.track_title == Listen.track_title,
            TrackDuration.duration_sec.is_not(None),
        )
        .values(duration_sec=TrackDuration.duration_sec)
        .execution_options(synchronize_session=False)
    )
    if user_id is not None:
        stmt = stmt.where(Listen.user_id == user_id)
    result = cast("CursorResult[Any]", await session.execute(stmt))
    return result.rowcount or 0


async def _unresolved(
    session: AsyncSession, source: str, limit: int | None, user_id: int | None
) -> list[Wanted]:
    stmt = (
        select(
            Listen.artist,
            Listen.track_title,
            func.mode().within_group(Listen.album),
            func.mode().within_group(Listen.artist_raw),
        )
        .outerjoin(
            TrackDuration,
            and_(
                TrackDuration.artist == Listen.artist,
                TrackDuration.track_title == Listen.track_title,
            ),
        )
        .where(
            Listen.duration_sec.is_(None),
            or_(
                TrackDuration.id.is_(None),
                and_(
                    TrackDuration.duration_sec.is_(None),
                    ~was_asked(TrackDuration.sources_asked, source),
                ),
            ),
        )
        .group_by(Listen.artist, Listen.track_title)
        .order_by(func.count().desc(), func.random())
    )
    if user_id is not None:
        stmt = stmt.where(Listen.user_id == user_id)
    if limit is not None:
        stmt = stmt.limit(limit)
    rows = (await session.execute(stmt)).all()
    return [wanted_for(artist, raw, title, album) for artist, title, album, raw in rows]


async def _remember(session: AsyncSession, item: Wanted, source: str, length: int | None) -> None:
    stmt = pg_insert(TrackDuration).values(
        artist=item.artist, track_title=item.title, duration_sec=length, sources_asked=[source]
    )
    await session.execute(
        stmt.on_conflict_do_update(
            constraint="uq_track_duration",
            set_={
                "duration_sec": func.coalesce(TrackDuration.duration_sec, stmt.excluded.duration_sec),
                "sources_asked": with_source(TrackDuration.sources_asked, source),
            },
        )
    )
