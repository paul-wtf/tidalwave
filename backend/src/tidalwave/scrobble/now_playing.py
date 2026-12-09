from __future__ import annotations

from collections.abc import Sequence
from datetime import UTC, datetime, timedelta

from sqlalchemy import delete, select
from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import NowPlaying
from tidalwave.scrobble.submissions import SubmittedListen
from tidalwave.spellings.service import album_alias_map, alias_map, track_alias_map

# How long a track counts as playing when the scrobbler did not send its length.
NOW_PLAYING_FALLBACK = timedelta(minutes=10)


def _now() -> datetime:
    return datetime.now(UTC)


async def _canonical(
    session: AsyncSession, user_id: int, listen: SubmittedListen
) -> tuple[str, str, str | None]:
    artist = (await alias_map(session, user_id)).get(listen.artist, listen.artist)
    album = listen.album
    if album is not None:
        album = (await album_alias_map(session, user_id)).get((artist, album), album)
    track = (await track_alias_map(session, user_id)).get((artist, listen.track), listen.track)
    return artist, track, album


async def set_playing(session: AsyncSession, user_id: int, listen: SubmittedListen) -> None:
    artist, track, album = await _canonical(session, user_id, listen)
    started = _now()
    length = (
        timedelta(seconds=listen.duration_sec) if listen.duration_sec else NOW_PLAYING_FALLBACK
    )
    values = {"artist": artist, "track": track, "album": album,
              "started_at": started, "expires_at": started + length}
    await session.execute(
        pg_insert(NowPlaying)
        .values(user_id=user_id, **values)
        .on_conflict_do_update(index_elements=[NowPlaying.user_id], set_=values)
    )


async def clear_if_playing(
    session: AsyncSession, user_id: int, listens: Sequence[SubmittedListen]
) -> None:
    playing = await session.get(NowPlaying, user_id)
    if playing is None:
        return
    for listen in listens:
        artist, track, _ = await _canonical(session, user_id, listen)
        if (artist, track) != (playing.artist, playing.track):
            continue
        # Scrobblers send a play once it counts, often halfway through the track.
        if listen.listened_at is not None and listen.duration_sec:
            ends = listen.listened_at + timedelta(seconds=listen.duration_sec)
            if ends > _now():
                playing.expires_at = ends
                await session.flush()
                return
        await session.execute(delete(NowPlaying).where(NowPlaying.user_id == user_id))
        return


async def current(session: AsyncSession, user_id: int) -> NowPlaying | None:
    return (
        await session.execute(
            select(NowPlaying).where(NowPlaying.user_id == user_id, NowPlaying.expires_at > _now())
        )
    ).scalar_one_or_none()
