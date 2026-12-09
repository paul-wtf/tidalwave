"""Where lengths, covers and genres come from, one adapter per source.

Each adapter answers ``None`` when its source knows nothing about the item,
which the caller records so the source is not asked again. It raises
``LookupUnavailable`` when the source cannot answer for the rest of the run
(rate limit, quota, Last.fm refusing the API key). Any other exception is a
failed request: nothing is recorded and the item is retried on a later run.
"""

from __future__ import annotations

import logging
from collections.abc import Awaitable, Callable, Sequence
from typing import Protocol, TypeVar

import httpx

from tidalwave.deezer.client import DeezerRateLimited
from tidalwave.enrich.matching import TrackCandidate, Wanted, pick_length
from tidalwave.lastfm.client import PRO_REQUIRED, LastfmError
from tidalwave.musicbrainz.client import MusicBrainzRateLimited

log = logging.getLogger(__name__)

_LASTFM_NOT_FOUND = 6
_LASTFM_RATE_LIMITED = 29

T = TypeVar("T")
R = TypeVar("R")


class LookupUnavailable(Exception):
    """This source cannot answer for the rest of the run."""


def lastfm_unavailable(e: LastfmError) -> bool:
    return e.code in (_LASTFM_RATE_LIMITED, PRO_REQUIRED)


async def ask_each(
    source: str,
    items: Sequence[T],
    ask: Callable[[T], Awaitable[R]],
    record: Callable[[T, R], Awaitable[None]],
) -> None:
    """Ask the source about each item and record its answer, stopping at the
    first ``LookupUnavailable`` and skipping items whose request failed."""
    for item in items:
        try:
            answer = await ask(item)
        except LookupUnavailable as e:
            log.warning("%s unavailable for the rest of this run: %s", source, e)
            return
        except (httpx.HTTPError, LastfmError) as e:
            log.warning("%s lookup failed for %s: %s", source, item, e)
            continue
        except Exception:
            log.exception("%s lookup errored for %s", source, item)
            continue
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
            return await self._client.get_track_info(wanted.artist, wanted.title)
        except LastfmError as e:
            if lastfm_unavailable(e):
                raise LookupUnavailable(str(e)) from e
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
