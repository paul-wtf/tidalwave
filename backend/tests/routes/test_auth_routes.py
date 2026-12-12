import pytest
from seed import add_user

from tidalwave.auth.session import COOKIE_NAME, SessionCodec


async def test_me_returns_401_when_anonymous(api):
    client, app = api
    resp = await client.get("/auth/me")
    assert resp.status_code == 401


async def test_me_returns_current_user(api, db_session):
    client, app = api
    user = await add_user(db_session, "alice", tidal_user_id="1234")
    cookie = SessionCodec("test-secret").encode(user.id)
    resp = await client.get("/auth/me", headers={"Cookie": f"{COOKIE_NAME}={cookie}"})
    assert resp.status_code == 200
    assert resp.json() == {
        "username": "alice",
        "is_admin": True,
        "timezone": None,
        "tidal_user_id": "1234",
        "weekly_report_webhook": None,
    }


async def _login(api, db_session):
    client, _ = api
    user = await add_user(db_session, "alice")
    cookie = SessionCodec("test-secret").encode(user.id)
    return client, user, {"Cookie": f"{COOKIE_NAME}={cookie}"}


async def test_me_includes_timezone_and_no_sync_fields(api, db_session):
    client, user, headers = await _login(api, db_session)
    user.timezone = "Europe/Berlin"
    await db_session.flush()

    body = (await client.get("/auth/me", headers=headers)).json()

    assert body["timezone"] == "Europe/Berlin"
    assert "disconnected" not in body
    assert "last_synced_at" not in body
    assert "last_played_at" not in body


@pytest.mark.parametrize("method", ["POST", "GET"])
async def test_sync_endpoint_is_gone(api, db_session, method):
    client, _, headers = await _login(api, db_session)

    resp = await client.request(method, "/auth/sync", headers=headers)

    assert resp.status_code in (404, 405)


async def test_patch_me_sets_timezone(api, db_session):
    client, user, headers = await _login(api, db_session)

    resp = await client.patch("/auth/me", json={"timezone": "Europe/Berlin"}, headers=headers)

    assert resp.status_code == 200
    assert resp.json()["timezone"] == "Europe/Berlin"
    await db_session.refresh(user)
    assert user.timezone == "Europe/Berlin"


async def test_patch_me_rejects_unknown_timezone(api, db_session):
    client, user, headers = await _login(api, db_session)

    resp = await client.patch("/auth/me", json={"timezone": "Mars/Olympus"}, headers=headers)

    assert resp.status_code == 422
    await db_session.refresh(user)
    assert user.timezone is None


@pytest.mark.parametrize("name", ["", "../etc/passwd", "/etc/passwd", "Europe", "Europe/"])
async def test_patch_me_rejects_malformed_timezone(api, db_session, name):
    client, user, headers = await _login(api, db_session)

    resp = await client.patch("/auth/me", json={"timezone": name}, headers=headers)

    assert resp.status_code == 422
    await db_session.refresh(user)
    assert user.timezone is None


async def test_patch_me_rejects_zoneinfo_name_postgres_does_not_know(
    api, db_session, monkeypatch
):
    from tidalwave.routes import auth as auth_module

    monkeypatch.setattr(auth_module, "ZoneInfo", lambda name: None)
    client, user, headers = await _login(api, db_session)

    resp = await client.patch("/auth/me", json={"timezone": "Mars/Olympus_Mons"}, headers=headers)

    assert resp.status_code == 422
    await db_session.refresh(user)
    assert user.timezone is None


async def test_patch_me_rejects_nul_in_timezone_without_a_server_error(api, db_session):
    client, user, headers = await _login(api, db_session)

    for tz in ("Europe/Berlin\x00", "\x00", "../etc/passwd", ""):
        resp = await client.patch("/auth/me", json={"timezone": tz}, headers=headers)
        assert resp.status_code == 422, tz
    await db_session.refresh(user)
    assert user.timezone is None


async def test_config_is_public_and_empty_by_default(api):
    client, app = api
    resp = await client.get("/auth/config")
    assert resp.status_code == 200
    assert resp.json() == {"linkhop_url": None}


async def test_config_reports_the_linkhop_url_without_a_trailing_slash(api, monkeypatch):
    from tidalwave.deps import get_settings

    client, app = api
    monkeypatch.setenv("TIDALWAVE_LINKHOP_URL", "https://linkhop.example/")
    get_settings.cache_clear()
    resp = await client.get("/auth/config")
    assert resp.json() == {"linkhop_url": "https://linkhop.example"}
