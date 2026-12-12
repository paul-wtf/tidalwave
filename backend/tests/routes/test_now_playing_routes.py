from datetime import UTC, datetime, timedelta

import pytest

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.models.db import AlbumArt, NowPlaying


def _auth(user_id: int) -> dict:
    return {"Cookie": f"{COOKIE_NAME}={SessionCodec('test-secret').encode(user_id)}"}


@pytest.fixture
async def alice(db_session):
    return await upsert_user_from_session(db_session, "alice", "SESSION", mode="open", allowlist=[])


async def _playing(db_session, user_id, *, album="OutRun", ends_in=timedelta(minutes=3)):
    now = datetime.now(UTC)
    db_session.add(NowPlaying(
        user_id=user_id, artist="Kavinsky", track="Nightcall", album=album,
        started_at=now, expires_at=now + ends_in,
    ))
    await db_session.flush()


async def test_now_playing_requires_login(api):
    client, _ = api
    assert (await client.get("/stats/now-playing")).status_code == 401


async def test_now_playing_returns_what_the_scrobbler_reported(api, alice, db_session):
    client, _ = api
    db_session.add(AlbumArt(artist="Kavinsky", album="OutRun", image_url="https://img/outrun.jpg"))
    await _playing(db_session, alice.id)

    resp = await client.get("/stats/now-playing", headers=_auth(alice.id))

    assert resp.status_code == 200
    assert resp.json() == {
        "track": "Nightcall", "artist": "Kavinsky", "album": "OutRun",
        "image_url": "https://img/outrun.jpg",
    }


async def test_now_playing_is_null_when_nothing_plays(api, alice, db_session):
    client, _ = api
    assert (await client.get("/stats/now-playing", headers=_auth(alice.id))).json() is None
    await _playing(db_session, alice.id, ends_in=timedelta(minutes=-1))
    assert (await client.get("/stats/now-playing", headers=_auth(alice.id))).json() is None


async def test_shared_now_playing_needs_the_share_to_opt_in(api, alice, db_session):
    client, _ = api
    await _playing(db_session, alice.id, album=None)
    tokens = {}
    for label, include in (("quiet", False), ("live", True)):
        created = await client.post(
            "/shares", json={"label": label, "include_now_playing": include},
            headers=_auth(alice.id),
        )
        assert created.status_code == 201
        tokens[label] = created.json()["share_token"]

    assert (await client.get(f"/shared/{tokens['quiet']}/now-playing")).json() is None
    assert (await client.get(f"/shared/{tokens['live']}/now-playing")).json() == {
        "track": "Nightcall", "artist": "Kavinsky", "album": None, "image_url": None,
    }
