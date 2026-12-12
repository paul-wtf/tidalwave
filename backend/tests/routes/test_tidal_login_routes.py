from datetime import UTC, datetime
from urllib.parse import parse_qs, urlsplit

import httpx
import pytest
import respx
from sqlalchemy import select

from seed import Scrobble, add_user, upsert_listens
from tidalwave.auth import flow
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.deps import get_settings
from tidalwave.models.db import AllowlistEntry, User

TOKEN = "https://auth.tidal.com/v1/oauth2/token"
ME = "https://openapi.tidal.com/v2/users/me"


def _session(user_id: int) -> str:
    return SessionCodec("test-secret").encode(user_id)


def _identity(tidal_id="42", email="ada@example.test", verified=True, first="Ada Lovelace"):
    return {"data": {"id": tidal_id, "attributes": {
        "email": email, "emailVerified": verified, "firstName": first,
    }}}


def _tidal(identity=None, token_status=200):
    respx.post(TOKEN).respond(token_status, json={"access_token": "tok"})
    respx.get(ME).respond(json=identity or _identity())


async def _start(client, intent=None) -> str:
    resp = await client.get("/auth/login", params={"intent": intent} if intent else None)
    assert resp.status_code == 307
    query = parse_qs(urlsplit(resp.headers["location"]).query)
    assert query["redirect_uri"] == ["http://test/auth/tidal/callback"]
    return query["state"][0]


async def _finish(client, state, **params):
    return await client.get("/auth/tidal/callback", params={"code": "c0de", "state": state, **params})


def _error(resp) -> dict:
    assert resp.status_code == 307
    parts = urlsplit(resp.headers["location"])
    assert parts.path == "/"
    return {k: v[0] for k, v in parse_qs(parts.query).items()}


def _cleared(resp, name) -> bool:
    return any(
        h.startswith(f"{name}=") and ("Max-Age=0" in h or "expires=Thu, 01 Jan 1970" in h)
        for h in resp.headers.get_list("set-cookie")
    )


async def test_login_redirects_to_tidal_with_pkce(api):
    client, _ = api
    resp = await client.get("/auth/login")
    assert resp.status_code == 307
    parts = urlsplit(resp.headers["location"])
    assert f"{parts.scheme}://{parts.netloc}{parts.path}" == "https://login.tidal.com/authorize"
    query = parse_qs(parts.query)
    assert query["scope"] == ["user.read"]
    assert query["code_challenge_method"] == ["S256"]
    assert flow.FLOW_COOKIE in client.cookies


@respx.mock
async def test_a_known_tidal_account_signs_straight_in(api, db_session):
    client, _ = api
    user = await add_user(db_session, "ada", tidal_user_id="42")
    _tidal()

    resp = await _finish(client, await _start(client))

    assert (resp.status_code, resp.headers["location"]) == (307, "/")
    assert SessionCodec("test-secret").decode(client.cookies[COOKIE_NAME]) == user.id
    assert _cleared(resp, flow.FLOW_COOKIE)
    token_request = respx.calls[0].request
    assert parse_qs(token_request.content.decode())["code_verifier"]


@respx.mock
async def test_a_new_account_chooses_a_name_and_gets_a_profile(api, db_session):
    client, _ = api
    _tidal()

    resp = await _finish(client, await _start(client))
    assert (resp.status_code, resp.headers["location"]) == (307, "/")
    assert COOKIE_NAME not in client.cookies

    pending = await client.get("/auth/pending")
    assert pending.json() == {"suggested_name": "Ada_Lovelace", "tidal_user_id": "42"}

    created = await client.post("/auth/register", json={"username": "ada"})
    assert created.status_code == 201
    assert created.json()["username"] == "ada"
    assert created.json()["tidal_user_id"] == "42"
    assert (await client.get("/auth/me")).json()["username"] == "ada"
    assert (await client.get("/auth/pending")).status_code == 404
    user = await db_session.scalar(select(User).where(User.tidal_user_id == "42"))
    assert user.is_admin


@respx.mock
async def test_registering_a_taken_or_invalid_name_is_refused(api, db_session):
    client, _ = api
    await add_user(db_session, "ada")
    _tidal()
    await _finish(client, await _start(client))

    assert (await client.post("/auth/register", json={"username": "ADA"})).status_code == 409
    assert (await client.post("/auth/register", json={"username": "a"})).status_code == 422
    assert (await client.get("/auth/pending")).status_code == 200


async def test_register_without_a_pending_sign_in_is_404(api):
    client, _ = api
    assert (await client.get("/auth/pending")).status_code == 404
    assert (await client.post("/auth/register", json={"username": "ada"})).status_code == 404
    client.cookies.set(flow.PENDING_COOKIE, "forged")
    assert (await client.get("/auth/pending")).status_code == 404


@respx.mock
async def test_denied_consent_is_reported(api):
    client, _ = api
    state = await _start(client)
    resp = await client.get("/auth/tidal/callback", params={"error": "access_denied", "state": state})
    assert _error(resp) == {"login_error": "denied"}
    assert _cleared(resp, flow.FLOW_COOKIE)


@respx.mock
async def test_a_state_mismatch_or_missing_flow_is_expired(api):
    client, _ = api
    _tidal()
    await _start(client)
    assert _error(await _finish(client, "other-state")) == {"login_error": "expired"}

    client.cookies.clear()
    assert _error(await _finish(client, "any")) == {"login_error": "expired"}

    client.cookies.set(flow.FLOW_COOKIE, "tampered")
    assert _error(await _finish(client, "any")) == {"login_error": "expired"}


@respx.mock
async def test_an_old_flow_cookie_is_expired(api, monkeypatch):
    client, _ = api
    _tidal()
    state = await _start(client)
    monkeypatch.setattr(flow, "FLOW_MAX_AGE", -1)
    assert _error(await _finish(client, state)) == {"login_error": "expired"}


@respx.mock
@pytest.mark.parametrize("broken", ["token", "identity"])
async def test_tidal_failures_are_reported(api, broken):
    client, _ = api
    if broken == "token":
        respx.post(TOKEN).respond(400, json={"error": "invalid_grant"})
    else:
        respx.post(TOKEN).respond(json={"access_token": "tok"})
        respx.get(ME).mock(side_effect=httpx.ConnectError("down"))
    assert _error(await _finish(client, await _start(client))) == {"login_error": "tidal"}


@pytest.fixture
def allowlist_mode(monkeypatch):
    monkeypatch.setenv("TIDALWAVE_REGISTRATION_MODE", "allowlist")
    monkeypatch.setenv("TIDALWAVE_REGISTRATION_ALLOWLIST", "ada@example.test")
    get_settings.cache_clear()


@respx.mock
@pytest.mark.parametrize(("email", "verified"), [
    ("ada@example.test", False), ("eve@example.test", True), (None, True),
])
async def test_allowlist_mode_turns_away_unlisted_or_unverified_accounts(
    api, allowlist_mode, email, verified
):
    client, _ = api
    _tidal(_identity(email=email, verified=verified))
    resp = await _finish(client, await _start(client))
    assert _error(resp) == {"login_error": "not_allowed", "tidal_id": "42"}
    assert flow.PENDING_COOKIE not in client.cookies


@respx.mock
async def test_allowlist_mode_lets_listed_and_runtime_added_emails_in(
    api, db_session, allowlist_mode
):
    client, _ = api
    _tidal(_identity(email="ADA@example.test"))
    await _finish(client, await _start(client))
    assert (await client.get("/auth/pending")).status_code == 200

    client.cookies.clear()
    db_session.add(AllowlistEntry(email="bob@example.test"))
    await db_session.flush()
    respx.get(ME).respond(json=_identity(tidal_id="7", email="bob@example.test"))
    await _finish(client, await _start(client))
    assert (await client.get("/auth/pending")).json()["tidal_user_id"] == "7"


@respx.mock
async def test_existing_profiles_sign_in_whatever_the_allowlist_says(
    api, db_session, allowlist_mode
):
    client, _ = api
    await add_user(db_session, "eve", tidal_user_id="9")
    _tidal(_identity(tidal_id="9", email="eve@example.test"))
    resp = await _finish(client, await _start(client))
    assert resp.headers["location"] == "/"
    assert COOKIE_NAME in client.cookies


async def test_attach_needs_a_session(api):
    client, _ = api
    assert (await client.get("/auth/login", params={"intent": "attach"})).status_code == 401


@respx.mock
async def test_attach_connects_an_old_profile(api, db_session):
    client, _ = api
    old = await add_user(db_session, "oldtimer")
    client.cookies.set(COOKIE_NAME, _session(old.id))
    _tidal()

    resp = await _finish(client, await _start(client, "attach"))

    assert resp.headers["location"] == "/"
    assert old.tidal_user_id == "42"
    assert (await client.get("/auth/me")).json()["tidal_user_id"] == "42"


@respx.mock
async def test_attach_takes_the_id_from_an_empty_profile(api, db_session):
    client, _ = api
    old = await add_user(db_session, "oldtimer")
    await add_user(db_session, "fresh", tidal_user_id="42")
    client.cookies.set(COOKIE_NAME, _session(old.id))
    _tidal()

    resp = await _finish(client, await _start(client, "attach"))

    assert resp.headers["location"] == "/"
    assert old.tidal_user_id == "42"
    assert await db_session.scalar(select(User).where(User.username == "fresh")) is None


@respx.mock
async def test_attach_refuses_an_id_on_a_profile_with_listens(api, db_session):
    client, _ = api
    old = await add_user(db_session, "oldtimer")
    other = await add_user(db_session, "other", tidal_user_id="42")
    await upsert_listens(db_session, other.id, [
        Scrobble(artist="A", track_title="T", album=None,
                 played_at=datetime(2026, 12, 1, tzinfo=UTC)),
    ])
    client.cookies.set(COOKIE_NAME, _session(old.id))
    _tidal()

    resp = await _finish(client, await _start(client, "attach"))

    assert _error(resp) == {"login_error": "in_use"}
    assert old.tidal_user_id is None


async def test_rename(api, db_session):
    client, _ = api
    alice = await add_user(db_session, "alice")
    await add_user(db_session, "bob")
    client.cookies.set(COOKIE_NAME, _session(alice.id))

    assert (await client.patch("/auth/me/username", json={"username": "BOB"})).status_code == 409
    assert (await client.patch("/auth/me/username", json={"username": "a b"})).status_code == 422
    renamed = await client.patch("/auth/me/username", json={"username": "Alice"})
    assert renamed.status_code == 200
    assert renamed.json()["username"] == "Alice"
    client.cookies.clear()
    assert (await client.patch("/auth/me/username", json={"username": "x1"})).status_code == 401
