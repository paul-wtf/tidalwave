from datetime import UTC, datetime

import httpx
from sqlalchemy import select

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.enrich.matching import Wanted
from tidalwave.enrich.sources import LookupUnavailable
from tidalwave.ingest.durations import fill_missing_durations
from tidalwave.ingest.repository import upsert_listens
from tidalwave.models.db import Listen, TrackDuration
from tidalwave.models.domain import Scrobble


class FakeLengths:
    """A length source answering from a dict keyed by (artist, title)."""

    def __init__(self, name, lengths=None, *, fail=None):
        self.name = name
        self.lengths = lengths or {}
        self.fail = fail or {}
        self.asked: list[Wanted] = []

    async def track_length(self, wanted):
        self.asked.append(wanted)
        key = (wanted.artist, wanted.title)
        if key in self.fail:
            raise self.fail[key]
        return self.lengths.get(key)


def _sc(artist, title, ts, album=None):
    return Scrobble(artist=artist, track_title=title, album=album,
                    played_at=datetime.fromtimestamp(ts, tz=UTC))


async def _user(db_session, name="alice"):
    return await upsert_user_from_session(db_session, name, "sk", mode="open", allowlist=[])


async def _lengths(db_session):
    rows = await db_session.execute(
        select(Listen.artist, Listen.track_title, Listen.duration_sec).order_by(Listen.played_at)
    )
    return [tuple(r) for r in rows.all()]


async def _cache(db_session):
    rows = (await db_session.execute(select(TrackDuration))).scalars().all()
    return {(r.artist, r.track_title): (r.duration_sec, sorted(r.sources_asked)) for r in rows}


async def test_first_source_wins_and_later_sources_skip_resolved_tracks(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [
        _sc("A", "song", 0), _sc("A", "song", 100), _sc("B", "other", 200),
    ])
    first = FakeLengths("musicbrainz", {("A", "song"): 215})
    second = FakeLengths("deezer", {("A", "song"): 999, ("B", "other"): 180})

    updated = await fill_missing_durations(db_session, [first, second])

    assert updated == 3
    assert await _lengths(db_session) == [("A", "song", 215), ("A", "song", 215), ("B", "other", 180)]
    assert [w.title for w in second.asked] == ["other"]


async def test_wanted_carries_album_and_raw_artist(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A, B", "song", 0, album="Record")],
                         aliases={"A, B": "A"})
    source = FakeLengths("musicbrainz")

    await fill_missing_durations(db_session, [source])

    assert source.asked == [Wanted(artist="A", artists=("A", "B"), title="song", album="Record")]


async def test_none_is_recorded_and_not_asked_again(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", "song", 0)])
    source = FakeLengths("musicbrainz")

    await fill_missing_durations(db_session, [source])
    await fill_missing_durations(db_session, [source])

    assert len(source.asked) == 1
    assert await _cache(db_session) == {("A", "song"): (None, ["musicbrainz"])}


async def test_unavailable_stops_only_that_source(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", "song", 0), _sc("B", "other", 100)])
    broken = FakeLengths("musicbrainz", fail={("A", "song"): LookupUnavailable("rate limited"),
                                               ("B", "other"): LookupUnavailable("rate limited")})
    fallback = FakeLengths("deezer", {("A", "song"): 200, ("B", "other"): 210})

    await fill_missing_durations(db_session, [broken, fallback])

    assert len(broken.asked) == 1
    assert await _lengths(db_session) == [("A", "song", 200), ("B", "other", 210)]
    assert all("musicbrainz" not in asked for _, asked in (await _cache(db_session)).values())


async def test_transient_error_records_nothing(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", "song", 0), _sc("B", "other", 100)])
    flaky = FakeLengths("musicbrainz", {("B", "other"): 190},
                        fail={("A", "song"): httpx.ConnectError("down")})

    await fill_missing_durations(db_session, [flaky])

    assert await _cache(db_session) == {("B", "other"): (190, ["musicbrainz"])}
    flaky.asked.clear()
    await fill_missing_durations(db_session, [flaky])
    assert [w.title for w in flaky.asked] == ["song"]


async def test_source_that_keeps_timing_out_is_dropped_for_the_run(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", f"s{i}", i) for i in range(6)])
    hung = FakeLengths("musicbrainz",
                       fail={("A", f"s{i}"): httpx.ReadTimeout("slow") for i in range(6)})
    fallback = FakeLengths("deezer", {("A", f"s{i}"): 200 for i in range(6)})

    await fill_missing_durations(db_session, [hung, fallback])

    assert len(hung.asked) == 3
    assert len(fallback.asked) == 6


async def test_one_failure_between_answers_does_not_drop_the_source(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [
        _sc("A", f"s{i}", i * 100 + n) for i in range(6) for n in range(6 - i)
    ])
    flaky = FakeLengths("musicbrainz", fail={
        ("A", "s1"): httpx.ReadTimeout("slow"), ("A", "s3"): httpx.ReadTimeout("slow"),
        ("A", "s5"): httpx.ReadTimeout("slow"),
    })

    await fill_missing_durations(db_session, [flaky])

    assert len(flaky.asked) == 6


async def test_existing_unknown_row_is_eligible_for_a_source_not_yet_asked(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", "song", 0)])
    db_session.add(TrackDuration(artist="A", track_title="song", duration_sec=None,
                                 sources_asked=["deezer"]))
    await db_session.flush()
    deezer = FakeLengths("deezer", {("A", "song"): 1})
    musicbrainz = FakeLengths("musicbrainz", {("A", "song"): 230})

    await fill_missing_durations(db_session, [deezer, musicbrainz])

    assert deezer.asked == []
    assert await _cache(db_session) == {("A", "song"): (230, ["deezer", "musicbrainz"])}
    assert await _lengths(db_session) == [("A", "song", 230)]


async def test_known_length_in_cache_is_applied_without_asking(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", "song", 0)])
    db_session.add(TrackDuration(artist="A", track_title="song", duration_sec=240))
    await db_session.flush()
    source = FakeLengths("musicbrainz")

    assert await fill_missing_durations(db_session, [source]) == 1
    assert source.asked == []


async def test_budget_limits_items_per_source(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [_sc("A", f"s{i}", i) for i in range(5)])
    capped = FakeLengths("musicbrainz")
    free = FakeLengths("deezer")

    await fill_missing_durations(db_session, [capped, free], budgets={"musicbrainz": 2})

    assert len(capped.asked) == 2
    assert len(free.asked) == 5


async def test_most_listened_track_first(db_session):
    user = await _user(db_session)
    await upsert_listens(db_session, user.id, [
        _sc("A", "rare", 0), _sc("B", "hit", 100), _sc("B", "hit", 200), _sc("B", "hit", 300),
    ])
    source = FakeLengths("musicbrainz")

    await fill_missing_durations(db_session, [source], budgets={"musicbrainz": 1})

    assert [w.title for w in source.asked] == ["hit"]


async def test_user_scope_limits_selection_and_update(db_session):
    alice = await _user(db_session, "alice")
    bob = await _user(db_session, "bob")
    await upsert_listens(db_session, alice.id, [_sc("A", "song", 0)])
    await upsert_listens(db_session, bob.id, [_sc("B", "other", 0)])
    source = FakeLengths("musicbrainz", {("A", "song"): 200, ("B", "other"): 210})

    assert await fill_missing_durations(db_session, [source], user_id=alice.id) == 1
    assert [w.title for w in source.asked] == ["song"]
