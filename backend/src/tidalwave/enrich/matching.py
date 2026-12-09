from __future__ import annotations

import re
import unicodedata
from collections import Counter
from collections.abc import Sequence
from dataclasses import dataclass

from tidalwave.spellings.normalize import _UNDECOMPOSED

MIN_LENGTH_SEC = 30
MAX_LENGTH_SEC = 3 * 60 * 60
MAX_CANDIDATES = 5

_CREDIT_PART = re.compile(r"[(\[]\s*(?:feat|ft|featuring|with|from)\b[^)\]]*[)\]]")
_EDITION_PART = re.compile(
    r"[(\[][^)\]]*\b(?:deluxe|remaster|remastered|expanded|edition|anniversary|bonus)\b[^)\]]*[)\]]"
)
_NOT_A_WORD = re.compile(r"[\W_]+")


@dataclass(frozen=True, slots=True)
class Wanted:
    artist: str
    artists: tuple[str, ...]
    title: str
    album: str | None


@dataclass(frozen=True, slots=True)
class TrackCandidate:
    title: str
    artists: tuple[str, ...]
    albums: tuple[str, ...]
    length_sec: int | None
    score: int
    full_credits: bool


def _fold(text: str) -> str:
    stripped = "".join(
        ch for ch in unicodedata.normalize("NFKD", text) if not unicodedata.combining(ch)
    )
    return stripped.casefold().translate(_UNDECOMPOSED)


def _words(text: str) -> str:
    return _NOT_A_WORD.sub(" ", text).strip()


def name_key(name: str) -> str:
    return _words(_fold(name))


def title_key(title: str) -> str:
    return _words(_CREDIT_PART.sub(" ", _fold(title)))


def album_key(album: str) -> str:
    return _words(_EDITION_PART.sub(" ", _CREDIT_PART.sub(" ", _fold(album))))


_CREDIT_PART_ANY_CASE = re.compile(_CREDIT_PART.pattern, re.IGNORECASE)


def bare_title(title: str) -> str:
    """The title as written, without its feat./with/from part: what a search asks for."""
    return " ".join(_CREDIT_PART_ANY_CASE.sub(" ", title).split()) or title


def split_artists(name: str) -> tuple[str, ...]:
    return tuple(part.strip() for part in name.split(", ") if part.strip())


def wanted_for(artist: str, artist_raw: str | None, title: str, album: str | None) -> Wanted:
    names: list[str] = []
    for whole in (artist, artist_raw or artist):
        for part in split_artists(whole):
            if part not in names:
                names.append(part)
    return Wanted(artist=artist, artists=tuple(names), title=title, album=album)


def _shares_artist(ours: Sequence[str], theirs: Sequence[str]) -> bool:
    return bool({name_key(a) for a in ours} & {name_key(a) for a in theirs})


def accepts(wanted: Wanted, c: TrackCandidate) -> bool:
    if c.length_sec is None or not MIN_LENGTH_SEC <= c.length_sec <= MAX_LENGTH_SEC:
        return False
    if title_key(c.title) != title_key(wanted.title):
        return False
    if not _shares_artist(wanted.artists, c.artists):
        return False
    if wanted.album is not None:
        return album_key(wanted.album) in {album_key(a) for a in c.albums}
    if len(wanted.artists) > 1:
        credited = {name_key(a) for a in c.artists}
        return c.full_credits and all(name_key(a) in credited for a in wanted.artists)
    return True


def pick_length(wanted: Wanted, candidates: Sequence[TrackCandidate]) -> int | None:
    best = sorted(candidates, key=lambda c: c.score, reverse=True)[:MAX_CANDIDATES]
    lengths = [c.length_sec for c in best if accepts(wanted, c) and c.length_sec is not None]
    if not lengths:
        return None
    counts = Counter(lengths)
    top = max(counts.values())
    return next(length for length in lengths if counts[length] == top)


def accepts_album(
    wanted_artists: tuple[str, ...], album: str, c_title: str, c_artists: tuple[str, ...]
) -> bool:
    return album_key(c_title) == album_key(album) and _shares_artist(wanted_artists, c_artists)
