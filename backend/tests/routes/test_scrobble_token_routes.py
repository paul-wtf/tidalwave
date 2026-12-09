from tidalwave.auth.service import upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.scrobble.tokens import authenticate


def _auth(user_id: int) -> dict:
    return {"Cookie": f"{COOKIE_NAME}={SessionCodec('test-secret').encode(user_id)}"}


async def _user(db_session, name="alice"):
    return await upsert_user_from_session(db_session, name, "sk", mode="open", allowlist=[])


async def test_routes_require_login(api):
    client, _ = api
    assert (await client.get("/auth/scrobble-tokens")).status_code == 401
    assert (await client.post("/auth/scrobble-tokens", json={})).status_code == 401
    assert (await client.delete("/auth/scrobble-tokens/1")).status_code == 401


async def test_create_list_and_delete(api, db_session):
    client, _ = api
    user = await _user(db_session)

    created = await client.post(
        "/auth/scrobble-tokens", json={"label": "  PC  "}, headers=_auth(user.id)
    )
    assert created.status_code == 201
    body = created.json()
    assert body["label"] == "PC"
    assert body["last_used_at"] is None
    assert await authenticate(db_session, body["token"]) is not None

    listed = (await client.get("/auth/scrobble-tokens", headers=_auth(user.id))).json()
    assert listed == [{k: body[k] for k in ("id", "label", "created_at", "last_used_at")}]

    gone = await client.delete(f"/auth/scrobble-tokens/{body['id']}", headers=_auth(user.id))
    assert gone.status_code == 204
    assert (await client.get("/auth/scrobble-tokens", headers=_auth(user.id))).json() == []


async def test_label_is_trimmed_limited_and_optional(api, db_session):
    client, _ = api
    user = await _user(db_session)
    empty = await client.post("/auth/scrobble-tokens", json={"label": "   "}, headers=_auth(user.id))
    assert empty.json()["label"] is None
    none = await client.post("/auth/scrobble-tokens", json={}, headers=_auth(user.id))
    assert none.json()["label"] is None
    long = await client.post(
        "/auth/scrobble-tokens", json={"label": "x" * 41}, headers=_auth(user.id)
    )
    assert long.status_code == 422


async def test_cannot_delete_someone_elses_token_over_http(api, db_session):
    client, _ = api
    alice = await _user(db_session, "alice")
    bob = await _user(db_session, "bob")
    made = await client.post("/auth/scrobble-tokens", json={}, headers=_auth(alice.id))
    resp = await client.delete(f"/auth/scrobble-tokens/{made.json()['id']}", headers=_auth(bob.id))
    assert resp.status_code == 404
