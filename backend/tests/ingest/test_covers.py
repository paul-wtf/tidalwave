from datetime import UTC, datetime

from sqlalchemy import select

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.enrich.sources import LookupUnavailable
from tidalwave.ingest.covers import fill_missing_covers
from tidalwave.ingest.repository import upsert_listens
from tidalwave.models.db import AlbumArt
from tidalwave.models.domain import AlbumInfo, Scrobble


class FakeCovers:
    def __init__(self, name, covers=None, *, fail=None):
        self.name = name
        self.covers = covers or {}
        self.fail = fail or {}
        self.asked: list[tuple[str, str | None, str]] = []

    async def album_cover(self, artist, artist_raw, album):
        self.asked.append((artist, artist_raw, album))
        if (artist, album) in self.fail:
            raise self.fail[(artist, album)]
        return self.covers.get((artist, album))


def _sc(artist, album, ts):
    return Scrobble(artist=artist, track_title="t", album=album,
                    played_at=datetime.fromtimestamp(ts, tz=UTC))


async def _setup(db_session, *scrobbles):
    user = await upsert_user_from_session(db_session, "alice", "sk", mode="open", allowlist=[])
    await upsert_listens(db_session, user.id, list(scrobbles))
    return user


async def _art(db_session):
    rows = (await db_session.execute(select(AlbumArt))).scalars().all()
    return {
        (r.artist, r.album): (r.image_url, r.mbid, r.track_count, sorted(r.sources_asked))
        for r in rows
    }


async def test_cover_from_second_source_fills_missing_image(db_session):
    await _setup(db_session, _sc("A", "One", 0), _sc("B", "Two", 10), _sc("C", None, 20))
    musicbrainz = FakeCovers("musicbrainz", {
        ("A", "One"): AlbumInfo(image_url="https://caa/one.jpg"),
        ("B", "Two"): AlbumInfo(mbid="rel-2", track_count=9),
    })
    deezer = FakeCovers("deezer", {("B", "Two"): AlbumInfo(image_url="https://dz/two.jpg")})

    written = await fill_missing_covers(db_session, [musicbrainz, deezer])

    assert written == 3
    assert await _art(db_session) == {
        ("A", "One"): ("https://caa/one.jpg", None, None, ["musicbrainz"]),
        ("B", "Two"): ("https://dz/two.jpg", "rel-2", 9, ["deezer", "musicbrainz"]),
    }
    assert [a for _, _, a in deezer.asked] == ["Two"]


async def test_existing_mbid_is_kept(db_session):
    await _setup(db_session, _sc("A", "One", 0))
    db_session.add(AlbumArt(artist="A", album="One", image_url=None, mbid="keep",
                            sources_asked=["deezer"]))
    await db_session.flush()
    musicbrainz = FakeCovers("musicbrainz", {
        ("A", "One"): AlbumInfo(image_url="https://caa/rg/front-250", mbid="other"),
    })

    await fill_missing_covers(db_session, [musicbrainz])

    assert await _art(db_session) == {
        ("A", "One"): ("https://caa/rg/front-250", "keep", None, ["deezer", "musicbrainz"]),
    }


async def test_albums_with_a_cover_are_not_asked(db_session):
    await _setup(db_session, _sc("A", "One", 0))
    db_session.add(AlbumArt(artist="A", album="One", image_url="https://have.jpg"))
    await db_session.flush()
    source = FakeCovers("deezer")

    assert await fill_missing_covers(db_session, [source]) == 0
    assert source.asked == []


async def test_unknown_album_is_recorded_and_not_asked_again(db_session):
    await _setup(db_session, _sc("A", "One", 0))
    source = FakeCovers("deezer")

    await fill_missing_covers(db_session, [source])
    await fill_missing_covers(db_session, [source])

    assert len(source.asked) == 1
    assert await _art(db_session) == {("A", "One"): (None, None, None, ["deezer"])}


async def test_unavailable_stops_only_that_source(db_session):
    await _setup(db_session, _sc("A", "One", 0), _sc("B", "Two", 10))
    broken = FakeCovers("musicbrainz", fail={("A", "One"): LookupUnavailable("rate limited"),
                                             ("B", "Two"): LookupUnavailable("rate limited")})
    fallback = FakeCovers("deezer")

    await fill_missing_covers(db_session, [broken, fallback])

    assert len(broken.asked) == 1
    assert len(fallback.asked) == 2


async def test_budget_limits_items_per_source(db_session):
    await _setup(db_session, *[_sc("A", f"Album {i}", i) for i in range(4)])
    capped = FakeCovers("musicbrainz")

    await fill_missing_covers(db_session, [capped], budgets={"musicbrainz": 3})

    assert len(capped.asked) == 3


async def test_raw_artist_is_passed_along(db_session):
    user = await upsert_user_from_session(db_session, "bob", "sk", mode="open", allowlist=[])
    await upsert_listens(db_session, user.id, [_sc("A, B", "One", 0)], aliases={"A, B": "A"})
    source = FakeCovers("deezer")

    await fill_missing_covers(db_session, [source])

    assert source.asked == [("A", "A, B", "One")]
