from __future__ import annotations

import asyncio
import time
from dataclasses import dataclass

import httpx

from tidalwave.enrich.matching import TrackCandidate, bare_title, split_artists

# Deezer allows 50 requests per 5 seconds per client.
MIN_INTERVAL = 0.11
SEARCH_LIMIT = 5
_QUOTA_EXCEEDED = 4


class DeezerRateLimited(Exception):
    pass


@dataclass(frozen=True, slots=True)
class AlbumHit:
    title: str
    artist: str
    cover_url: str | None


def _quoted(text: str) -> str:
    return '"' + " ".join(text.replace('"', " ").split()) + '"'


def _first(artist: str) -> str:
    return next(iter(split_artists(artist)), artist)


class DeezerClient:
    def __init__(
        self,
        http: httpx.AsyncClient,
        *,
        base_url: str = "https://api.deezer.com",
        min_interval: float = MIN_INTERVAL,
    ) -> None:
        self._http = http
        self._base = base_url.rstrip("/")
        self._min_interval = min_interval
        self._last_request: float | None = None

    async def _search(self, path: str, query: str) -> list[dict]:
        if self._last_request is not None:
            wait = self._last_request + self._min_interval - time.monotonic()
            if wait > 0:
                await asyncio.sleep(wait)
        self._last_request = time.monotonic()
        resp = await self._http.get(
            f"{self._base}/{path}", params={"q": query, "limit": str(SEARCH_LIMIT)}
        )
        resp.raise_for_status()
        data = resp.json()
        error = data.get("error")
        if error:
            if isinstance(error, dict) and error.get("code") == _QUOTA_EXCEEDED:
                raise DeezerRateLimited
            return []
        return [hit for hit in data.get("data") or [] if isinstance(hit, dict)]

    async def search_tracks(self, artist: str, title: str) -> list[TrackCandidate]:
        hits = await self._search(
            "search", f"artist:{_quoted(_first(artist))} track:{_quoted(bare_title(title))}"
        )
        return [
            TrackCandidate(
                title=str(hit.get("title") or ""),
                artists=(str((hit.get("artist") or {}).get("name") or ""),),
                albums=(str((hit.get("album") or {}).get("title") or ""),),
                length_sec=int(hit["duration"]) if hit.get("duration") else None,
                score=100 - index,
                full_credits=False,
            )
            for index, hit in enumerate(hits)
        ]

    async def search_albums(self, artist: str, album: str) -> list[AlbumHit]:
        hits = await self._search(
            "search/album", f"artist:{_quoted(_first(artist))} album:{_quoted(album)}"
        )
        return [
            AlbumHit(
                title=str(hit.get("title") or ""),
                artist=str((hit.get("artist") or {}).get("name") or ""),
                cover_url=hit.get("cover_medium") or None,
            )
            for hit in hits
        ]
