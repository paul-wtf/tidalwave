from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass
from datetime import datetime

from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.auth.profiles import create_profile
from tidalwave.models.db import Listen, User


async def add_user(
    session: AsyncSession, username: str, *, tidal_user_id: str | None = None
) -> User:
    return await create_profile(session, username=username, tidal_user_id=tidal_user_id)


@dataclass(frozen=True, slots=True)
class Scrobble:
    artist: str
    track_title: str
    album: str | None
    played_at: datetime | None
    track_mbid: str | None = None
    artist_mbid: str | None = None
    album_mbid: str | None = None
    loved: bool = False


async def upsert_listens(
    session: AsyncSession,
    user_id: int,
    scrobbles: list[Scrobble],
    *,
    aliases: Mapping[str, str] | None = None,
    album_aliases: Mapping[tuple[str, str], str] | None = None,
    track_aliases: Mapping[tuple[str, str], str] | None = None,
) -> int:
    """Insert dated scrobbles as listens with the column defaults (source
    ``lastfm``), skipping duplicates; returns how many rows went in."""
    aliases = aliases or {}
    album_aliases = album_aliases or {}
    track_aliases = track_aliases or {}
    rows = []
    for s in scrobbles:
        if s.played_at is None:
            continue
        artist = aliases.get(s.artist, s.artist)
        album = album_aliases.get((artist, s.album), s.album) if s.album is not None else None
        rows.append({
            "user_id": user_id,
            "track_title": track_aliases.get((artist, s.track_title), s.track_title),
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
    inserted = 0
    for start in range(0, len(rows), 2000):
        result = await session.execute(
            pg_insert(Listen).values(rows[start:start + 2000])
            .on_conflict_do_nothing(constraint="uq_listen_dedup")
            .returning(Listen.id)
        )
        inserted += len(result.fetchall())
    return inserted
