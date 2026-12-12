from __future__ import annotations

from collections.abc import Mapping

from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import Listen
from tidalwave.models.domain import Scrobble

# Postgres binds at most 32767 parameters per statement. Dividing by the column
# count gives the largest number of rows a single INSERT can carry.
_PG_MAX_BIND_PARAMS = 32767


async def upsert_listens(
    session: AsyncSession,
    user_id: int,
    scrobbles: list[Scrobble],
    *,
    aliases: Mapping[str, str] | None = None,
    album_aliases: Mapping[tuple[str, str], str] | None = None,
    track_aliases: Mapping[tuple[str, str], str] | None = None,
) -> int:
    """Insert datable scrobbles, skipping any without a timestamp and any duplicates.

    Returns the number of rows actually inserted. Scrobbles with ``played_at is None``
    (now-playing tracks and dateless tracks) are skipped — they cannot be stored because
    ``played_at`` is part of the dedup key and is NOT NULL. ``aliases`` maps a
    spelling the user merged to the name it is stored under.
    """
    aliases = aliases or {}
    album_aliases = album_aliases or {}
    track_aliases = track_aliases or {}
    rows = []
    for s in scrobbles:
        if s.played_at is None:
            continue
        artist = aliases.get(s.artist, s.artist)
        album = album_aliases.get((artist, s.album), s.album) if s.album is not None else None
        track = track_aliases.get((artist, s.track_title), s.track_title)
        rows.append({
            "user_id": user_id,
            "track_title": track,
            "track_title_raw": s.track_title,
            "artist": artist,
            "artist_raw": s.artist,
            "album": album,
            "album_raw": s.album,
            "played_at": s.played_at,
            "track_mbid": s.track_mbid,
            "artist_mbid": s.artist_mbid,
            "album_mbid": s.album_mbid,
            "loved": s.loved,
        })
    if not rows:
        return 0
    # A first backfill spans the whole listening history, which is far more rows than
    # one statement can bind — insert in chunks that stay under the parameter limit.
    chunk_size = _PG_MAX_BIND_PARAMS // len(rows[0])
    inserted = 0
    for start in range(0, len(rows), chunk_size):
        stmt = (
            pg_insert(Listen)
            .values(rows[start : start + chunk_size])
            .on_conflict_do_nothing(constraint="uq_listen_dedup")
            .returning(Listen.id)
        )
        result = await session.execute(stmt)
        inserted += len(result.fetchall())
    return inserted
