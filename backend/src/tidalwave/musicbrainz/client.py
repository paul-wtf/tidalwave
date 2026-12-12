from __future__ import annotations

import asyncio
import re
import time
from dataclasses import dataclass
from importlib.metadata import version

import httpx

from tidalwave.enrich.matching import TrackCandidate, bare_title, name_key, split_artists

# MusicBrainz blocks clients that do not say who they are and how to reach them.
USER_AGENT = f"tidalwave/{version('tidalwave')} (https://github.com/paul-wtf/tidalwave)"

# MusicBrainz allows one request per second per client; the margin covers jitter.
MIN_INTERVAL = 1.1

BUSY_ATTEMPTS = 5
MAX_RETRY_AFTER = 5

_YEAR = re.compile(r"\d{4}")


def _seconds(value: str | None) -> int | None:
    try:
        return int(value) if value is not None else None
    except ValueError:
        return None
_UNKNOWN_ID = (400, 404)


class MusicBrainzRateLimited(Exception):
    pass


class MusicBrainzBusy(Exception):
    pass


def _year(date: object) -> int | None:
    match = _YEAR.match(date) if isinstance(date, str) else None
    return int(match.group()) if match else None


def _release_year(release: dict) -> int | None:
    # A release carries the date of its own pressing, which for a reissue is
    # decades after the album first came out. The release group has that date.
    group = release.get("release-group") or {}
    return _year(group.get("first-release-date")) or _year(release.get("date"))


class MusicBrainzClient:
    def __init__(
        self, http: httpx.AsyncClient, *, base_url: str, min_interval: float = MIN_INTERVAL
    ) -> None:
        self._http = http
        self._base = base_url.rstrip("/")
        self._min_interval = min_interval
        self._last_request: float | None = None

    async def _get(self, path: str, params: dict[str, str]) -> dict | None:
        for attempt in range(1, BUSY_ATTEMPTS + 1):
            if self._last_request is not None:
                wait = self._last_request + self._min_interval - time.monotonic()
                if wait > 0:
                    await asyncio.sleep(wait)
            self._last_request = time.monotonic()
            resp = await self._http.get(
                f"{self._base}/{path}",
                params={**params, "fmt": "json"},
                headers={"User-Agent": USER_AGENT},
                follow_redirects=True,
            )
            if resp.status_code != 503:
                break
            # The search servers shed load with a 503 and "Retry-After: 1" even
            # for a client well under the rate limit.
            retry_after = _seconds(resp.headers.get("Retry-After"))
            if retry_after is None or retry_after > MAX_RETRY_AFTER:
                raise MusicBrainzRateLimited
            if attempt == BUSY_ATTEMPTS:
                raise MusicBrainzBusy
            await asyncio.sleep(max(retry_after, attempt))
        if resp.status_code in _UNKNOWN_ID:
            return None
        resp.raise_for_status()
        return resp.json()

    async def release_year(self, release_mbid: str) -> int | None:
        """Year the album of this release first came out, or None if unknown."""
        data = await self._get(f"release/{release_mbid}", {"inc": "release-groups"})
        return _release_year(data) if data is not None else None

    async def track_release_year(self, track_mbid: str) -> int | None:
        """Earliest year among the releases that hold this track id."""
        data = await self._get("release", {"track": track_mbid, "inc": "release-groups"})
        if data is None:
            return None
        years = [y for r in data.get("releases", []) if (y := _release_year(r)) is not None]
        return min(years) if years else None

    async def _search(self, entity: str, query: str) -> list[dict]:
        data = await self._get(entity, {"query": query, "limit": str(SEARCH_LIMIT)})
        if data is None:
            return []
        key = "release-groups" if entity == "release-group" else f"{entity}s"
        return list(data.get(key) or [])

    async def search_recordings(self, artist: str, title: str) -> list[TrackCandidate]:
        hits = await self._search(
            "recording",
            f'recording:"{_escape(bare_title(title))}" AND artist:"{_escape(_first(artist))}"',
        )
        return [
            TrackCandidate(
                title=str(hit.get("title") or ""),
                artists=_credited(hit),
                albums=tuple(str(r.get("title") or "") for r in hit.get("releases") or []),
                length_sec=int(hit["length"]) // 1000 if hit.get("length") else None,
                score=int(hit.get("score") or 0),
                full_credits=True,
            )
            for hit in hits
        ]

    async def search_release_groups(self, artist: str, album: str) -> list[ReleaseGroupHit]:
        hits = await self._search(
            "release-group",
            f'releasegroup:"{_escape(album)}" AND artist:"{_escape(_first(artist))}"',
        )
        return [
            ReleaseGroupHit(
                id=str(hit["id"]),
                title=str(hit.get("title") or ""),
                artists=_credited(hit),
                release_id=next((str(r["id"]) for r in hit.get("releases") or []), None),
            )
            for hit in hits
            if hit.get("id")
        ]

    async def artist_genres(self, name: str) -> list[tuple[str, int]] | None:
        """Genres of the artist with exactly this name, counts scaled so the
        strongest is 100. None when MusicBrainz has no artist of that name."""
        hits = await self._search("artist", f'artist:"{_escape(name)}"')
        wanted = name_key(name)
        match = next(
            (
                h for h in sorted(hits, key=lambda h: int(h.get("score") or 0), reverse=True)
                if h.get("id") and name_key(str(h.get("name") or "")) == wanted
            ),
            None,
        )
        if match is None:
            return None
        data = await self._get(f"artist/{match['id']}", {"inc": "genres tags"})
        if data is None:
            return None
        votes = [
            (str(g["name"]), int(g.get("count") or 0))
            for g in (data.get("genres") or data.get("tags") or [])
            if g.get("name")
        ]
        top = max((count for _, count in votes), default=0)
        if top <= 0:
            return []
        votes.sort(key=lambda v: v[1], reverse=True)
        return [(genre, round(100 * count / top)) for genre, count in votes]


SEARCH_LIMIT = 5
_LUCENE_SPECIAL = set('+-&|!(){}[]^"~*?:\\/')


@dataclass(frozen=True, slots=True)
class ReleaseGroupHit:
    id: str
    title: str
    artists: tuple[str, ...]
    release_id: str | None


def _escape(text: str) -> str:
    return "".join(f"\\{ch}" if ch in _LUCENE_SPECIAL else ch for ch in text)


def _first(artist: str) -> str:
    return next(iter(split_artists(artist)), artist)


def _credited(hit: dict) -> tuple[str, ...]:
    return tuple(
        str(credit.get("name") or "")
        for credit in hit.get("artist-credit") or []
        if isinstance(credit, dict) and credit.get("name")
    )
