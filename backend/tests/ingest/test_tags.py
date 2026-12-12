from datetime import UTC, datetime

import httpx
from sqlalchemy import select, text

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.enrich.sources import LookupUnavailable
from tidalwave.ingest.repository import upsert_listens
from tidalwave.enrich.genres import pick_genres
from tidalwave.ingest.tags import fill_missing_artist_tags
from tidalwave.models.db import ArtistTags
from tidalwave.models.domain import Scrobble


def test_pick_genres_keeps_weighty_tags_lower_cased_in_order():
    raw = [("Industrial Metal", 100), ("metal", 71), ("industrial", 66), ("rock", 37),
           ("hard rock", 12), ("heavy metal", 10)]
    assert pick_genres("Rammstein", raw) == ["industrial metal", "metal", "industrial", "rock"]


def test_pick_genres_drops_non_genre_tags():
    raw = [("pop", 100), ("female vocalists", 71), ("80s", 52), ("seen live", 50),
           ("Cher", 45), ("favorites", 44), ("1998", 43), ("2010s", 42), ("american", 41),
           ("dance", 40)]
    assert pick_genres("Cher", raw) == ["pop", "dance"]


def test_pick_genres_matches_the_artist_name_loosely():
    assert pick_genres("Daft Punk", [("daftpunk", 100), ("DAFT PUNK", 90), ("house", 80)]) == [
        "house"
    ]


def test_pick_genres_caps_the_list_and_skips_duplicates():
    raw = [("a", 100), ("A", 99), ("b", 98), ("c", 97), ("d", 96), ("e", 95), ("f", 94)]
    assert pick_genres("X", raw) == ["a", "b", "c", "d", "e"]


class FakeGenres:
    def __init__(self, name, genres=None, errors=None):
        self.name = name
        self.genres = genres or {}
        self.errors = errors or {}
        self.calls: list[str] = []

    async def artist_genres(self, artist):
        self.calls.append(artist)
        if artist in self.errors:
            raise self.errors[artist]
        return self.genres.get(artist)


async def _seed(db_session, artists):
    user = await upsert_user_from_session(db_session, "alice", "sk", mode="open", allowlist=[])
    await upsert_listens(db_session, user.id, [
        Scrobble(artist=a, track_title="t", album=None,
                 played_at=datetime.fromtimestamp(i * 10, tz=UTC))
        for i, a in enumerate(artists)
    ])
    return user


async def _rows(db_session):
    rows = (await db_session.execute(select(ArtistTags))).scalars().all()
    return {r.artist: (r.tags, sorted(r.sources_asked)) for r in rows}


async def test_artists_without_tags_are_remembered_per_source(db_session):
    await _seed(db_session, ["Daft Punk", "Daft Punk", "Nobody"])
    musicbrainz = FakeGenres("musicbrainz", {"Daft Punk": ["electronic", "house"]})

    assert await fill_missing_artist_tags(db_session, [musicbrainz]) == 2
    assert await _rows(db_session) == {
        "Daft Punk": (["electronic", "house"], ["musicbrainz"]), "Nobody": ([], ["musicbrainz"]),
    }
    assert await fill_missing_artist_tags(db_session, [musicbrainz]) == 0
    assert sorted(musicbrainz.calls) == ["Daft Punk", "Nobody"]


async def test_empty_tags_from_another_source_get_a_second_chance_on_musicbrainz(db_session):
    await _seed(db_session, ["Nobody"])
    db_session.add(ArtistTags(artist="Nobody", tags=[], sources_asked=["lastfm"]))
    await db_session.flush()
    musicbrainz = FakeGenres("musicbrainz", {"Nobody": ["hardstyle"]})

    assert await fill_missing_artist_tags(db_session, [musicbrainz]) == 1
    assert await _rows(db_session) == {"Nobody": (["hardstyle"], ["lastfm", "musicbrainz"])}


async def test_known_tags_are_not_overwritten_or_asked(db_session):
    await _seed(db_session, ["Daft Punk"])
    db_session.add(ArtistTags(artist="Daft Punk", tags=["house"], sources_asked=["lastfm"]))
    await db_session.flush()
    musicbrainz = FakeGenres("musicbrainz", {"Daft Punk": ["french house"]})

    assert await fill_missing_artist_tags(db_session, [musicbrainz]) == 0
    assert musicbrainz.calls == []


async def test_failed_lookup_writes_no_row_and_is_retried(db_session):
    await _seed(db_session, ["A", "B"])
    source = FakeGenres("musicbrainz", {"A": ["rock"]}, {"A": httpx.ConnectError("down")})

    assert await fill_missing_artist_tags(db_session, [source]) == 1
    assert await _rows(db_session) == {"B": ([], ["musicbrainz"])}

    source.errors.clear()
    source.calls.clear()
    assert await fill_missing_artist_tags(db_session, [source]) == 1
    assert source.calls == ["A"]


async def test_unavailable_stops_only_that_source(db_session):
    await _seed(db_session, ["A", "B"])
    broken = FakeGenres("deezer", errors={"A": LookupUnavailable("x"), "B": LookupUnavailable("x")})
    fallback = FakeGenres("musicbrainz", {"A": ["rock"], "B": ["pop"]})

    assert await fill_missing_artist_tags(db_session, [broken, fallback]) == 2
    assert len(broken.calls) == 1


async def test_budget_limits_artists_per_source(db_session):
    await _seed(db_session, ["A", "B", "C"])
    capped = FakeGenres("musicbrainz")
    assert await fill_missing_artist_tags(db_session, [capped], budgets={"musicbrainz": 2}) == 2
    assert len(capped.calls) == 2


async def test_budgeted_pick_rotates_past_artists_that_keep_failing(db_session):
    await _seed(db_session, [*[f"Bad {i}" for i in range(30)], "Good"])
    source = FakeGenres("musicbrainz", {"Good": ["rock"]},
                        {f"Bad {i}": httpx.ConnectError("down") for i in range(30)})

    await db_session.execute(text("SELECT setseed(0.42)"))
    for _ in range(300):
        if await fill_missing_artist_tags(db_session, [source], budgets={"musicbrainz": 3}):
            break
    else:
        raise AssertionError("the good artist was never picked")


async def test_most_listened_artist_first(db_session):
    await _seed(db_session, ["Top", "Top", "Top", "Top", "Rare"])
    source = FakeGenres("musicbrainz", {"Top": ["rock"], "Rare": ["pop"]})
    assert await fill_missing_artist_tags(db_session, [source], budgets={"musicbrainz": 1}) == 1
    assert source.calls == ["Top"]
