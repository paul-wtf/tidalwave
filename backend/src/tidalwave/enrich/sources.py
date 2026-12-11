"""Where lengths, covers and genres come from, one adapter per source.

Each adapter answers ``None`` when its source knows nothing about the item,
which the caller records so the source is not asked again. It raises
``LookupUnavailable`` when the source cannot answer for the rest of the run
(rate limit, quota, Last.fm refusing the API key). Any other exception is a
failed request: nothing is recorded and the item is retried on a later run.
"""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable, Sequence
from typing import Protocol, TypeVar

import httpx

from tidalwave.deezer.client import AlbumHit, DeezerRateLimited
from tidalwave.enrich.matching import (
    MAX_CANDIDATES,
    TrackCandidate,
    Wanted,
    accepts_album,
    pick_length,
    split_artists,
    wanted_for,
)
from tidalwave.enrich.genres import pick_genres
from tidalwave.lastfm.client import PRO_REQUIRED, LastfmError
from tidalwave.models.domain import AlbumInfo
from tidalwave.musicbrainz.client import MusicBrainzBusy, MusicBrainzRateLimited, ReleaseGroupHit

log = logging.getLogger(__name__)

_LASTFM_NOT_FOUND = 6
_LASTFM_RATE_LIMITED = 29
LASTFM_PAUSE = 0.1
# A source that hangs costs a full client timeout per item; three in a row and
# the rest of its budget goes unasked this run.
MAX_FAILURES_IN_A_ROW = 3

T = TypeVar("T")
R = TypeVar("R")


class LookupUnavailable(Exception):
    """This source cannot answer for the rest of the run."""


def lastfm_unavailable(e: LastfmError) -> bool:
    return e.code in (_LASTFM_RATE_LIMITED, PRO_REQUIRED)


async def _ask_lastfm(call: Awaitable[R]) -> R:
    try:
        return await call
    except LastfmError as e:
        if lastfm_unavailable(e):
            raise LookupUnavailable(str(e)) from e
        raise
    finally:
        await asyncio.sleep(LASTFM_PAUSE)


async def ask_each(
    source: str,
    items: Sequence[T],
    ask: Callable[[T], Awaitable[R]],
    record: Callable[[T, R], Awaitable[None]],
) -> None:
    """Ask the source about each item and record its answer, stopping at the
    first ``LookupUnavailable`` or after ``MAX_FAILURES_IN_A_ROW`` failed
    requests, and skipping items whose request failed."""
    failures = 0
    for item in items:
        try:
            answer = await ask(item)
        except LookupUnavailable as e:
            log.warning("%s unavailable for the rest of this run: %s", source, e)
            return
        except (httpx.HTTPError, LastfmError, MusicBrainzBusy) as e:
            log.warning("%s lookup failed for %s: %s", source, item, e)
            failures += 1
            if failures >= MAX_FAILURES_IN_A_ROW:
                log.warning("%s failed %s times in a row, skipping it this run", source, failures)
                return
            continue
        except Exception:
            log.exception("%s lookup errored for %s", source, item)
            continue
        failures = 0
        await record(item, answer)


class LengthSource(Protocol):
    name: str

    async def track_length(self, wanted: Wanted) -> int | None: ...


class TrackInfoClient(Protocol):
    async def get_track_info(self, artist: str, track: str) -> int | None: ...


class RecordingSearch(Protocol):
    async def search_recordings(self, artist: str, title: str) -> list[TrackCandidate]: ...


class TrackSearch(Protocol):
    async def search_tracks(self, artist: str, title: str) -> list[TrackCandidate]: ...


class LastfmLengths:
    name = "lastfm"

    def __init__(self, client: TrackInfoClient) -> None:
        self._client = client

    async def track_length(self, wanted: Wanted) -> int | None:
        try:
            return await _ask_lastfm(self._client.get_track_info(wanted.artist, wanted.title))
        except LastfmError as e:
            if e.code == _LASTFM_NOT_FOUND:
                return None
            raise


class MusicBrainzLengths:
    name = "musicbrainz"

    def __init__(self, client: RecordingSearch) -> None:
        self._client = client

    async def track_length(self, wanted: Wanted) -> int | None:
        try:
            found = await self._client.search_recordings(wanted.artist, wanted.title)
        except MusicBrainzRateLimited as e:
            raise LookupUnavailable("MusicBrainz is rate limiting") from e
        return pick_length(wanted, found)


CAA = "https://coverartarchive.org"


class CoverSource(Protocol):
    name: str

    async def album_cover(
        self, artist: str, artist_raw: str | None, album: str
    ) -> AlbumInfo | None: ...


class AlbumInfoClient(Protocol):
    async def get_album_info(self, artist: str, album: str) -> AlbumInfo: ...


class ReleaseGroupSearch(Protocol):
    async def search_release_groups(self, artist: str, album: str) -> list[ReleaseGroupHit]: ...


class AlbumSearch(Protocol):
    async def search_albums(self, artist: str, album: str) -> list[AlbumHit]: ...


class LastfmCovers:
    name = "lastfm"

    def __init__(self, client: AlbumInfoClient) -> None:
        self._client = client

    async def album_cover(self, artist: str, artist_raw: str | None, album: str) -> AlbumInfo:
        return await _ask_lastfm(self._client.get_album_info(artist, album))


class MusicBrainzCovers:
    name = "musicbrainz"

    def __init__(self, client: ReleaseGroupSearch, http: httpx.AsyncClient) -> None:
        self._client = client
        self._http = http

    async def album_cover(
        self, artist: str, artist_raw: str | None, album: str
    ) -> AlbumInfo | None:
        try:
            groups = await self._client.search_release_groups(artist, album)
        except MusicBrainzRateLimited as e:
            raise LookupUnavailable("MusicBrainz is rate limiting") from e
        ours = wanted_for(artist, artist_raw, album, album).artists
        group = next(
            (g for g in groups[:MAX_CANDIDATES] if accepts_album(ours, album, g.title, g.artists)),
            None,
        )
        if group is None:
            return None
        url = f"{CAA}/release-group/{group.id}/front-250"
        resp = await self._http.head(url, follow_redirects=True)
        if resp.status_code == 404:
            return AlbumInfo(image_url=None, mbid=group.release_id)
        resp.raise_for_status()
        return AlbumInfo(image_url=url, mbid=group.release_id)


class DeezerCovers:
    name = "deezer"

    def __init__(self, client: AlbumSearch) -> None:
        self._client = client

    async def album_cover(
        self, artist: str, artist_raw: str | None, album: str
    ) -> AlbumInfo | None:
        try:
            hits = await self._client.search_albums(artist, album)
        except DeezerRateLimited as e:
            raise LookupUnavailable("Deezer quota exceeded") from e
        ours = wanted_for(artist, artist_raw, album, album).artists
        hit = next(
            (
                h for h in hits[:MAX_CANDIDATES]
                if h.cover_url and accepts_album(ours, album, h.title, (h.artist,))
            ),
            None,
        )
        return AlbumInfo(image_url=hit.cover_url) if hit is not None else None


class GenreSource(Protocol):
    name: str

    async def artist_genres(self, artist: str) -> list[str] | None: ...


class TopTagsClient(Protocol):
    async def get_artist_top_tags(self, artist: str) -> list[tuple[str, int]]: ...


class ArtistGenresClient(Protocol):
    async def artist_genres(self, name: str) -> list[tuple[str, int]] | None: ...


class LastfmGenres:
    name = "lastfm"

    def __init__(self, client: TopTagsClient) -> None:
        self._client = client

    async def artist_genres(self, artist: str) -> list[str]:
        return pick_genres(artist, await _ask_lastfm(self._client.get_artist_top_tags(artist)))


class MusicBrainzGenres:
    name = "musicbrainz"

    def __init__(self, client: ArtistGenresClient) -> None:
        self._client = client

    async def artist_genres(self, artist: str) -> list[str] | None:
        """Genres of the artist by its full name, or else, for a joined name such
        as "A, B", of its first artist. "Earth, Wind & Fire" is a name of its own."""
        first = next(iter(split_artists(artist)), artist)
        for name in dict.fromkeys((artist, first)):
            try:
                votes = await self._client.artist_genres(name)
            except MusicBrainzRateLimited as e:
                raise LookupUnavailable("MusicBrainz is rate limiting") from e
            if votes is not None:
                return pick_genres(name, votes)
        return None


class DeezerLengths:
    name = "deezer"

    def __init__(self, client: TrackSearch) -> None:
        self._client = client

    async def track_length(self, wanted: Wanted) -> int | None:
        try:
            found = await self._client.search_tracks(wanted.artist, wanted.title)
        except DeezerRateLimited as e:
            raise LookupUnavailable("Deezer quota exceeded") from e
        return pick_length(wanted, found)
