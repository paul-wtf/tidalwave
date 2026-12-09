from datetime import UTC, datetime, timedelta

import pytest
from sqlalchemy import select

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.models.db import ArtistMerge, Listen, ScrobbleToken, TrackDuration
from tidalwave.scrobble.submissions import (
    SubmissionError,
    SubmittedListen,
    parse_submission,
    store_listens,
)
from tidalwave.scrobble.tokens import create_token

T0 = 1796800000


def _listen(**meta):
    info = meta.pop("additional_info", None)
    ts = meta.pop("listened_at", T0)
    track = {"artist_name": "Nova Rail", "track_name": "Glass Hour", **meta}
    if info is not None:
        track["additional_info"] = info
    item: dict = {"track_metadata": track}
    if ts is not None:
        item["listened_at"] = ts
    return item


def _body(listen_type="single", *items):
    return {"listen_type": listen_type, "payload": list(items) or [_listen()]}


@pytest.mark.parametrize(("body", "message"), [
    ([], "Invalid JSON document submitted."),
    ({"listen_type": "bogus", "payload": [_listen()]},
     "listen_type must be one of single, playing_now, import."),
    ({"listen_type": "single", "payload": []}, "payload must be a non-empty list."),
    ({"listen_type": "single"}, "payload must be a non-empty list."),
    (_body("single", _listen(), _listen()), "single and playing_now take exactly one listen."),
    (_body("import", *[_listen()] * 1001), "import takes at most 1000 listens."),
    (_body("single", _listen(artist_name="")),
     "track_metadata.artist_name and track_metadata.track_name are required."),
    (_body("single", {"listened_at": T0}),
     "track_metadata.artist_name and track_metadata.track_name are required."),
    (_body("single", _listen(listened_at=None)), "listened_at is required for single and import."),
    (_body("import", _listen(listened_at="yesterday")), "listened_at must be an integer timestamp."),
    (_body("playing_now", _listen()), "playing_now must not carry listened_at."),
])
def test_rejected_payloads(body, message):
    with pytest.raises(SubmissionError) as e:
        parse_submission(body)
    assert str(e.value) == message


@pytest.mark.parametrize("stamp", [10**20, 10**12, 1000, 1033410599])
def test_timestamps_outside_the_listenbrainz_range_are_rejected(stamp):
    with pytest.raises(SubmissionError) as e:
        parse_submission(_body("single", _listen(listened_at=stamp)))
    assert str(e.value) == "listened_at must lie between 2002-10-01 and now."


def test_single_listen_is_parsed():
    sub = parse_submission(_body("single", _listen(release_name=" Glass Hour ")))
    assert sub.listen_type == "single"
    assert sub.listens == (SubmittedListen(
        artist="Nova Rail", track="Glass Hour", album="Glass Hour",
        listened_at=datetime.fromtimestamp(T0, tz=UTC), duration_sec=None,
        track_mbid=None, album_mbid=None, artist_mbid=None,
    ),)


def test_playing_now_without_or_with_null_listened_at():
    assert parse_submission(_body("playing_now", _listen(listened_at=None))).listens[0].listened_at is None
    nulled = _listen(listened_at=None)
    nulled["listened_at"] = None
    assert parse_submission(_body("playing_now", nulled)).listen_type == "playing_now"


def test_duration_ms_wins_over_duration():
    sub = parse_submission(_body("single", _listen(additional_info={"duration_ms": 201480, "duration": 5})))
    assert sub.listens[0].duration_sec == 201
    sub = parse_submission(_body("single", _listen(additional_info={"duration": 187})))
    assert sub.listens[0].duration_sec == 187


@pytest.mark.parametrize("info", [{"duration": 0}, {"duration_ms": 999}, {"duration": 10801},
                                  {"duration": "long"}, {"duration": True}])
def test_out_of_range_or_odd_length_is_dropped(info):
    assert parse_submission(_body("single", _listen(additional_info=info))).listens[0].duration_sec is None


def test_mbids_are_mapped():
    info = {"release_mbid": "rel", "track_mbid": "trk", "recording_mbid": "rec",
            "artist_mbids": ["a1", "a2"]}
    listen = parse_submission(_body("single", _listen(additional_info=info))).listens[0]
    assert (listen.album_mbid, listen.track_mbid, listen.artist_mbid) == ("rel", "trk", "a1")
    empty = parse_submission(_body("single", _listen(additional_info={"release_mbid": ""})))
    assert empty.listens[0].album_mbid is None


def _sl(artist="Nova Rail", track="Glass Hour", at=T0, album=None, duration=None):
    return SubmittedListen(
        artist=artist, track=track, album=album,
        listened_at=datetime.fromtimestamp(at, tz=UTC), duration_sec=duration,
        track_mbid=None, album_mbid=None, artist_mbid=None,
    )


async def _setup(db_session):
    user = await upsert_user_from_session(db_session, "alice", "sk", mode="open", allowlist=[])
    first, _ = await create_token(db_session, user.id, "PC")
    second, _ = await create_token(db_session, user.id, "Phone")
    return user, first, second


async def _stored(db_session):
    rows = await db_session.execute(
        select(Listen.artist, Listen.artist_raw, Listen.track_title, Listen.source,
               Listen.scrobble_token_id, Listen.duration_sec).order_by(Listen.played_at, Listen.id)
    )
    return [tuple(r) for r in rows.all()]


async def test_single_listen_is_stored_as_scrobble(db_session):
    user, pc, _ = await _setup(db_session)
    assert await store_listens(db_session, user.id, pc.id, [_sl(duration=201)]) == 1
    assert await _stored(db_session) == [
        ("Nova Rail", "Nova Rail", "Glass Hour", "scrobble", pc.id, 201),
    ]


async def test_submission_uses_merge_aliases(db_session):
    user, pc, _ = await _setup(db_session)
    db_session.add(ArtistMerge(user_id=user.id, variant="Nova Rail, Kite Sun", canonical="Nova Rail"))
    await db_session.flush()

    await store_listens(db_session, user.id, pc.id, [_sl(artist="Nova Rail, Kite Sun")])

    assert (await _stored(db_session))[0][:2] == ("Nova Rail", "Nova Rail, Kite Sun")


async def test_retry_with_same_timestamp_is_dropped(db_session):
    user, pc, _ = await _setup(db_session)
    await store_listens(db_session, user.id, pc.id, [_sl()])
    assert await store_listens(db_session, user.id, pc.id, [_sl()]) == 0


async def test_same_play_from_other_token_is_dropped(db_session):
    user, pc, phone = await _setup(db_session)
    await store_listens(db_session, user.id, pc.id, [_sl()])
    assert await store_listens(db_session, user.id, phone.id, [_sl(at=T0 + 4)]) == 0
    assert await store_listens(
        db_session, user.id, phone.id, [_sl(artist="Nova Rail, Kite Sun", at=T0 + 3)]
    ) == 0


async def test_repeat_play_through_same_token_is_kept(db_session):
    user, pc, _ = await _setup(db_session)
    await store_listens(db_session, user.id, pc.id, [_sl()])
    assert await store_listens(db_session, user.id, pc.id, [_sl(at=T0 + 201)]) == 1


async def test_import_batch_with_two_plays_of_one_track_keeps_both(db_session):
    user, _, phone = await _setup(db_session)
    assert await store_listens(db_session, user.id, phone.id, [_sl(), _sl(at=T0 + 200)]) == 2


async def test_one_existing_listen_covers_only_one_submitted_play(db_session):
    user, pc, phone = await _setup(db_session)
    await store_listens(db_session, user.id, pc.id, [_sl()])
    assert await store_listens(db_session, user.id, phone.id, [_sl(at=T0 + 2), _sl(at=T0 + 210)]) == 1


async def test_submitted_length_fills_unknown_cache_row_but_not_known_one(db_session):
    user, pc, _ = await _setup(db_session)
    db_session.add_all([
        TrackDuration(artist="Nova Rail", track_title="Glass Hour", duration_sec=None,
                      sources_asked=["lastfm"]),
        TrackDuration(artist="Nova Rail", track_title="Paper Crown", duration_sec=180),
    ])
    await db_session.flush()

    await store_listens(db_session, user.id, pc.id, [
        _sl(duration=201), _sl(track="Paper Crown", at=T0 + 300, duration=175),
        _sl(track="New One", at=T0 + 600, duration=99),
    ])

    rows = (await db_session.execute(select(TrackDuration))).scalars().all()
    assert {(r.track_title, r.duration_sec) for r in rows} == {
        ("Glass Hour", 201), ("Paper Crown", 180), ("New One", 99),
    }


async def test_last_used_at_is_set(db_session):
    user, pc, _ = await _setup(db_session)
    before = datetime.now(UTC) - timedelta(seconds=5)
    await store_listens(db_session, user.id, pc.id, [_sl()])
    used = (await db_session.execute(
        select(ScrobbleToken.last_used_at).where(ScrobbleToken.id == pc.id)
    )).scalar_one()
    assert used is not None and used >= before
