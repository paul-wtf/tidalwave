from __future__ import annotations

import logging
import time

import httpx
from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.ingest.service import RecentTracksSource
from tidalwave.lastfm.availability import LastfmAvailability
from tidalwave.lastfm.client import LastfmError
from tidalwave.models.db import AlbumArt, User
from tidalwave.scrobble.now_playing import current
from tidalwave.spellings.service import album_alias_map, alias_map, track_alias_map

log = logging.getLogger(__name__)

# The frontend asks every 30 seconds per open tab. Half of that keeps the answer
# fresh while several tabs or reloads still cost one Last.fm request.
NOW_PLAYING_TTL = 15.0

Cache = dict[int, tuple[float, dict | None]]


def _clock() -> float:
    return time.monotonic()


async def _shown(
    session: AsyncSession, artist: str, track: str, album: str | None, image_url: str | None
) -> dict:
    if image_url is None and album is not None:
        image_url = await session.scalar(
            select(AlbumArt.image_url).where(
                AlbumArt.artist == artist, AlbumArt.album == album
            )
        )
    return {"track": track, "artist": artist, "album": album, "image_url": image_url}


async def _ask(
    session: AsyncSession,
    client: RecentTracksSource,
    user: User,
    availability: LastfmAvailability,
) -> dict | None:
    try:
        page = await client.get_recent_tracks(
            user.lastfm_username, limit=1, session_key=user.lastfm_session_key
        )
    except (LastfmError, httpx.HTTPError) as e:
        log.warning("now playing unavailable for %s: %s", user.lastfm_username, e)
        if isinstance(e, LastfmError) and e.unavailable:
            availability.mark_unavailable()
        return None
    playing = next((s for s in page.scrobbles if s.now_playing), None)
    if playing is None:
        return None
    aliases = await alias_map(session, user.id)
    album_aliases = await album_alias_map(session, user.id)
    track_aliases = await track_alias_map(session, user.id)
    artist = aliases.get(playing.artist, playing.artist)
    album = (
        album_aliases.get((artist, playing.album), playing.album)
        if playing.album is not None
        else None
    )
    track = track_aliases.get((artist, playing.track_title), playing.track_title)
    return await _shown(session, artist, track, album, playing.image_url)


async def now_playing(
    cache: Cache,
    session: AsyncSession,
    client: RecentTracksSource,
    user_id: int,
    availability: LastfmAvailability,
) -> dict | None:
    """What a scrobbler last reported as playing, or else what Last.fm reports."""
    reported = await current(session, user_id)
    if reported is not None:
        return await _shown(session, reported.artist, reported.track, reported.album, None)
    if not availability.available():
        return None
    cached = cache.get(user_id)
    if cached is not None and _clock() - cached[0] < NOW_PLAYING_TTL:
        return cached[1]
    user = await session.get(User, user_id)
    if user is None or user.disconnected:
        return None
    result = await _ask(session, client, user, availability)
    cache[user_id] = (_clock(), result)
    return result
