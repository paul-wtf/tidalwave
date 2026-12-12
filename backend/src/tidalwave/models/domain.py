from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class AlbumInfo:
    image_url: str | None = None
    mbid: str | None = None
    track_count: int | None = None
