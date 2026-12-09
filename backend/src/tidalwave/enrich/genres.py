from __future__ import annotations

import re

# Weights are relative to the artist's strongest tag (100). Below a fifth of
# that a tag is usually one listener's opinion.
MIN_TAG_WEIGHT = 20
MAX_TAGS = 5

# Tags that say something about the listener, the singer or the country
# instead of the music.
NON_GENRE_TAGS = frozenset({
    "seen live", "favorites", "favourites", "favorite", "favourite",
    "favorite artists", "favourite artists", "love", "awesome", "beautiful",
    "all", "under 2000 listeners", "spotify",
    "female vocalists", "female vocalist", "male vocalists", "male vocalist",
    "american", "usa", "british", "uk", "english", "german", "french", "swedish",
    "canadian", "australian", "japanese",
})
_YEAR_OR_DECADE = re.compile(r"(\d{4}|(\d{2})?\d0)s?")


def _squash(name: str) -> str:
    return re.sub(r"[\W_]+", "", name.casefold())


def pick_genres(artist: str, tags: list[tuple[str, int]]) -> list[str]:
    own_name = _squash(artist)
    genres: list[str] = []
    for name, weight in tags:
        tag = name.strip().lower()
        if (
            weight < MIN_TAG_WEIGHT
            or not tag
            or tag in genres
            or tag in NON_GENRE_TAGS
            or _YEAR_OR_DECADE.fullmatch(tag)
            or _squash(tag) == own_name
        ):
            continue
        genres.append(tag)
        if len(genres) == MAX_TAGS:
            break
    return genres
