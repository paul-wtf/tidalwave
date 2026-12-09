from datetime import UTC, datetime, timedelta

import pytest
from sqlalchemy import select

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.deps import get_lastfm_client
from tidalwave.models.db import AlbumArt, ArtistMerge, Listen, ScrobbleToken
from tidalwave.scrobble import now_playing as stored_now_playing
from tidalwave.scrobble.tokens import create_token

T0 = 1796800000
SUBMIT = "/listenbrainz/1/submit-listens"


class NoLastfm:
    calls = 0

    async def get_recent_tracks(self, *args, **kwargs):
        NoLastfm.calls += 1
        raise AssertionError("Last.fm must not be asked")


@pytest.fixture
async def alice(db_session):
    return await upsert_user_from_session(db_session, "alice", "SESSION", mode="open", allowlist=[])


@pytest.fixture
async def token(db_session, alice):
    _, raw = await create_token(db_session, alice.id, "PC")
    return raw


def _cookie(user_id: int) -> dict:
    return {"Cookie": f"{COOKIE_NAME}={SessionCodec('test-secret').encode(user_id)}"}


def _listen(ts=T0, **meta):
    item = {"track_metadata": {"artist_name": "Nova Rail", "track_name": "Glass Hour",
                               "release_name": "Glass Hour", **meta}}
    if ts is not None:
        item["listened_at"] = ts
    return item


async def test_validate_token_valid_and_invalid(api, token):
    client, _ = api
    ok = await client.get("/listenbrainz/1/validate-token", headers={"Authorization": f"Token {token}"})
    assert ok.status_code == 200
    assert ok.json() == {"code": 200, "message": "Token valid.", "valid": True, "user_name": "alice"}
    bad = await client.get("/listenbrainz/1/validate-token", headers={"Authorization": "Token nope"})
    assert bad.status_code == 200
    assert bad.json() == {"code": 200, "message": "Token invalid.", "valid": False}
    missing = await client.get("/listenbrainz/1/validate-token")
    assert missing.json()["valid"] is False


async def test_validate_token_accepts_lowercase_scheme(api, token):
    client, _ = api
    resp = await client.get("/listenbrainz/1/validate-token", headers={"Authorization": f"token {token}"})
    assert resp.json()["user_name"] == "alice"


async def test_validate_token_accepts_query_parameter(api, token):
    client, _ = api
    resp = await client.get(f"/listenbrainz/1/validate-token?token={token}")
    assert resp.json()["valid"] is True


async def test_submit_requires_token(api):
    client, _ = api
    resp = await client.post(SUBMIT, json={"listen_type": "single", "payload": [_listen()]},
                             headers={"Authorization": "Token nope"})
    assert resp.status_code == 401
    assert resp.json() == {"code": 401, "error": "Invalid authorization token."}


async def test_submit_single_stores_listen(api, token, db_session):
    client, _ = api
    resp = await client.post(
        SUBMIT,
        json={"listen_type": "single",
              "payload": [_listen(additional_info={"duration": 201, "isrc": "X"})]},
        headers={"Authorization": f"Token {token}"},
    )
    assert resp.status_code == 200
    assert resp.json() == {"status": "ok"}
    listen = (await db_session.execute(select(Listen))).scalar_one()
    assert (listen.artist, listen.track_title, listen.duration_sec, listen.source) == (
        "Nova Rail", "Glass Hour", 201, "scrobble",
    )
    assert listen.played_at == datetime.fromtimestamp(T0, tz=UTC)


async def test_submit_import_batch(api, token, db_session):
    client, _ = api
    payload = [_listen(T0), _listen(T0 + 300, track_name="Paper Crown")]
    resp = await client.post(SUBMIT, json={"listen_type": "import", "payload": payload},
                             headers={"Authorization": f"token {token}"})
    assert resp.json() == {"status": "ok"}
    assert len((await db_session.execute(select(Listen))).scalars().all()) == 2


async def test_submit_rejects_bad_payload_with_message(api, token):
    client, _ = api
    resp = await client.post(SUBMIT, json={"listen_type": "single", "payload": []},
                             headers={"Authorization": f"Token {token}"})
    assert resp.status_code == 400
    assert resp.json() == {"code": 400, "error": "payload must be a non-empty list."}
    broken = await client.post(SUBMIT, content=b"{not json",
                               headers={"Authorization": f"Token {token}",
                                        "Content-Type": "application/json"})
    assert broken.status_code == 400
    assert broken.json() == {"code": 400, "error": "Invalid JSON document submitted."}


async def test_playing_now_marks_the_token_as_used(api, token, db_session):
    client, _ = api
    await _play_now(client, token)
    used = (await db_session.execute(select(ScrobbleToken.last_used_at))).scalar_one()
    assert used is not None


async def test_submit_accepts_the_token_as_query_parameter(api, token):
    client, _ = api
    resp = await client.post(f"{SUBMIT}?token={token}",
                             json={"listen_type": "single", "payload": [_listen()]})
    assert resp.json() == {"status": "ok"}


async def test_disconnected_user_can_still_submit(api, token, alice, db_session):
    client, _ = api
    alice.disconnected = True
    await db_session.flush()
    resp = await client.post(SUBMIT, json={"listen_type": "single", "payload": [_listen()]},
                             headers={"Authorization": f"Token {token}"})
    assert resp.json() == {"status": "ok"}


async def _play_now(client, token, **meta):
    return await client.post(
        f"{SUBMIT}?return_msid=true",
        json={"listen_type": "playing_now", "payload": [_listen(None, **meta)]},
        headers={"Authorization": f"token {token}"},
    )


async def test_playing_now_shows_in_now_playing_route(api, token, alice, db_session):
    client, app = api
    app.dependency_overrides[get_lastfm_client] = lambda: NoLastfm()
    db_session.add(AlbumArt(artist="Nova Rail", album="Glass Hour", image_url="https://img/gh.jpg"))
    await db_session.flush()

    assert (await _play_now(client, token)).json() == {"status": "ok"}

    resp = await client.get("/stats/now-playing", headers=_cookie(alice.id))
    assert resp.json() == {"track": "Glass Hour", "artist": "Nova Rail", "album": "Glass Hour",
                           "image_url": "https://img/gh.jpg"}
    assert (await db_session.execute(select(Listen))).scalars().all() == []


async def test_now_playing_uses_merge_aliases(api, token, alice, db_session):
    client, app = api
    app.dependency_overrides[get_lastfm_client] = lambda: NoLastfm()
    db_session.add(ArtistMerge(user_id=alice.id, variant="Nova Rail, Kite Sun",
                               canonical="Nova Rail"))
    await db_session.flush()

    await _play_now(client, token, artist_name="Nova Rail, Kite Sun")

    resp = await client.get("/stats/now-playing", headers=_cookie(alice.id))
    assert resp.json()["artist"] == "Nova Rail"


async def test_single_without_length_clears_playing_now(api, token, alice, db_session):
    client, app = api
    app.dependency_overrides[get_lastfm_client] = lambda: NoLastfm()
    app.state.lastfm_availability.mark_unavailable()
    await _play_now(client, token)
    await client.post(SUBMIT, json={"listen_type": "single", "payload": [_listen()]},
                      headers={"Authorization": f"Token {token}"})
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is None


async def test_single_scrobbled_mid_track_keeps_playing_until_the_track_ends(
    api, token, alice, monkeypatch
):
    client, app = api
    app.state.lastfm_availability.mark_unavailable()
    started = int(datetime.now(UTC).timestamp()) - 100
    await _play_now(client, token)
    await client.post(
        SUBMIT,
        json={"listen_type": "single",
              "payload": [_listen(started, additional_info={"duration": 200})]},
        headers={"Authorization": f"Token {token}"},
    )
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is not None
    ended = datetime.fromtimestamp(started + 201, tz=UTC)
    monkeypatch.setattr(stored_now_playing, "_now", lambda: ended)
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is None


async def test_single_for_a_track_already_over_clears_playing_now(api, token, alice):
    client, app = api
    app.state.lastfm_availability.mark_unavailable()
    await _play_now(client, token)
    await client.post(
        SUBMIT,
        json={"listen_type": "single", "payload": [_listen(T0, additional_info={"duration": 200})]},
        headers={"Authorization": f"Token {token}"},
    )
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is None


async def test_playing_now_expires(api, token, alice, db_session, monkeypatch):
    client, app = api
    app.state.lastfm_availability.mark_unavailable()
    await _play_now(client, token, additional_info={"duration_ms": 200000})
    later = datetime.now(UTC) + timedelta(seconds=201)
    monkeypatch.setattr(stored_now_playing, "_now", lambda: later)
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is None


async def test_playing_now_without_length_lasts_ten_minutes(api, token, alice, monkeypatch):
    client, app = api
    app.state.lastfm_availability.mark_unavailable()
    await _play_now(client, token)
    nine = datetime.now(UTC) + timedelta(minutes=9)
    monkeypatch.setattr(stored_now_playing, "_now", lambda: nine)
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is not None
    monkeypatch.setattr(stored_now_playing, "_now", lambda: nine + timedelta(minutes=2))
    assert (await client.get("/stats/now-playing", headers=_cookie(alice.id))).json() is None


async def test_cors_preflight_on_listenbrainz_only(api):
    client, _ = api
    headers = {"Origin": "https://desktop.tidal.com", "Access-Control-Request-Method": "POST",
               "Access-Control-Request-Headers": "authorization,content-type"}
    lb = await client.options(SUBMIT, headers=headers)
    assert lb.status_code == 200
    assert lb.headers["access-control-allow-origin"] == "*"
    assert "authorization" in lb.headers["access-control-allow-headers"].lower()
    stats = await client.options("/stats/summary", headers=headers)
    assert "access-control-allow-origin" not in stats.headers


async def test_cors_header_on_actual_submit(api, token):
    client, _ = api
    resp = await client.post(SUBMIT, json={"listen_type": "single", "payload": [_listen()]},
                             headers={"Authorization": f"Token {token}",
                                      "Origin": "https://desktop.tidal.com"})
    assert resp.headers["access-control-allow-origin"] == "*"


async def test_doubled_slash_reaches_submit(api, token):
    client, _ = api
    resp = await client.post("/listenbrainz//1/submit-listens",
                             json={"listen_type": "single", "payload": [_listen()]},
                             headers={"Authorization": f"Token {token}"})
    assert resp.json() == {"status": "ok"}
    ok = await client.get("/listenbrainz//1/validate-token", headers={"Authorization": f"Token {token}"})
    assert ok.json()["valid"] is True
