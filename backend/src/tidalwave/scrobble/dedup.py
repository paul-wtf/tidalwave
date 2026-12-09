from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any

from sqlalchemy import DateTime, Integer, Row, and_, column, or_, select
from sqlalchemy import values as sa_values
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.enrich.matching import split_artists
from tidalwave.imports.service import DEDUP_WINDOW
from tidalwave.models.db import Listen
from tidalwave.spellings.normalize import spelling_key, track_key

# Two bind parameters per play; Postgres allows 32767 per statement.
_CHUNK = 10_000


@dataclass(frozen=True, slots=True)
class PlayKey:
    artist_raw: str
    artist: str
    track: str
    played_at: datetime


def _artist_keys(*names: str) -> set[str]:
    keys = set()
    for name in names:
        keys.add(spelling_key(name))
        keys.update(spelling_key(part) for part in split_artists(name))
    return keys


async def covered(
    session: AsyncSession,
    user_id: int,
    plays: Sequence[PlayKey],
    *,
    skip_token_id: int | None = None,
    only_source: str | None = None,
) -> set[int]:
    """Indexes of the plays that a stored listen of the user already stands for:
    the same track by a shared artist within ``DEDUP_WINDOW``. Each stored listen
    stands for at most one play, the closest. Listens that came through
    ``skip_token_id`` never count, so a track played twice through one scrobbler
    stays two listens."""
    pairs = []
    for start in range(0, len(plays), _CHUNK):
        wanted = sa_values(
            column("i", Integer), column("t", DateTime(timezone=True)), name="plays"
        ).data([(i, plays[i].played_at) for i in range(start, min(start + _CHUNK, len(plays)))])
        stmt = (
            select(wanted.c.i, Listen.id, Listen.artist, Listen.artist_raw, Listen.track_title,
                   Listen.track_title_raw, Listen.played_at)
            .join(Listen, and_(
                Listen.user_id == user_id,
                Listen.played_at >= wanted.c.t - DEDUP_WINDOW,
                Listen.played_at <= wanted.c.t + DEDUP_WINDOW,
            ))
        )
        if skip_token_id is not None:
            stmt = stmt.where(
                or_(Listen.scrobble_token_id.is_(None), Listen.scrobble_token_id != skip_token_id)
            )
        if only_source is not None:
            stmt = stmt.where(Listen.source == only_source)
        pairs.extend(_matches(plays, (await session.execute(stmt)).all()))
    found: set[int] = set()
    used: set[int] = set()
    for _, i, listen_id in sorted(pairs):
        if i in found or listen_id in used:
            continue
        found.add(i)
        used.add(listen_id)
    return found


def _matches(plays: Sequence[PlayKey], rows: Sequence[Row[Any]]) -> list[tuple[Any, int, int]]:
    pairs = []
    for i, listen_id, artist, artist_raw, title, title_raw, played_at in rows:
        play = plays[i]
        if track_key(play.track) not in {track_key(title), track_key(title_raw)}:
            continue
        if not _artist_keys(artist, artist_raw) & _artist_keys(play.artist, play.artist_raw):
            continue
        pairs.append((abs(played_at - play.played_at), i, listen_id))
    return pairs
