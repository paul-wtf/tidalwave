from datetime import UTC, datetime

import pytest
from sqlalchemy import func, select

from seed import Scrobble, add_user, upsert_listens
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.deps import get_settings
from tidalwave.models.db import Listen, Share, User


def _auth(user_id: int) -> dict:
    return {"Cookie": f"{COOKIE_NAME}={SessionCodec('test-secret').encode(user_id)}"}


async def _users(db_session):
    admin = await add_user(db_session, "paul", tidal_user_id="1")
    bob = await add_user(db_session, "bob")
    return admin, bob


@pytest.fixture
def env_allowlist(monkeypatch):
    monkeypatch.setenv("TIDALWAVE_REGISTRATION_MODE", "allowlist")
    monkeypatch.setenv(
        "TIDALWAVE_REGISTRATION_ALLOWLIST", "Dave@example.test, erin@example.test, oldname"
    )
    get_settings.cache_clear()


ADMIN_REQUESTS = [
    ("GET", "/auth/admin/users", None),
    ("DELETE", "/auth/admin/users/1", None),
    ("GET", "/auth/admin/allowlist", None),
    ("POST", "/auth/admin/allowlist", {"email": "carol@example.test"}),
    ("DELETE", "/auth/admin/allowlist/carol@example.test", None),
]


@pytest.mark.parametrize(("method", "path", "body"), ADMIN_REQUESTS)
async def test_admin_routes_need_a_session(api, method, path, body):
    client, _ = api
    resp = await client.request(method, path, json=body)
    assert resp.status_code == 401


@pytest.mark.parametrize(("method", "path", "body"), ADMIN_REQUESTS)
async def test_admin_routes_refuse_users_who_are_not_admins(api, db_session, method, path, body):
    client, _ = api
    _, bob = await _users(db_session)
    resp = await client.request(method, path, json=body, headers=_auth(bob.id))
    assert resp.status_code == 403


async def test_users_lists_everyone_with_listens(api, db_session):
    client, _ = api
    admin, bob = await _users(db_session)
    await upsert_listens(db_session, bob.id, [
        Scrobble(artist="Kavinsky", track_title="Nightcall", album=None,
                 played_at=datetime(2026, 11, 1, 12, tzinfo=UTC)),
        Scrobble(artist="Kavinsky", track_title="Roadgame", album=None,
                 played_at=datetime(2026, 11, 1, 13, tzinfo=UTC)),
    ])
    await db_session.flush()

    resp = await client.get("/auth/admin/users", headers=_auth(admin.id))

    assert resp.status_code == 200
    rows = {row["username"]: row for row in resp.json()}
    assert set(rows) == {"paul", "bob"}
    assert (rows["paul"]["is_admin"], rows["paul"]["listens"]) == (True, 0)
    assert (rows["bob"]["is_admin"], rows["bob"]["listens"]) == (False, 2)
    assert (rows["paul"]["tidal_linked"], rows["bob"]["tidal_linked"]) == (True, False)
    assert all("disconnected" not in row and "last_synced_at" not in row for row in rows.values())
    assert rows["bob"]["id"] == bob.id
    assert datetime.fromisoformat(rows["bob"]["created_at"]).tzinfo is not None


async def test_admin_deletes_another_user_with_all_their_data(api, db_session):
    client, _ = api
    admin, bob = await _users(db_session)
    for user in (bob, admin):
        await upsert_listens(db_session, user.id, [
            Scrobble(artist="Kavinsky", track_title="Nightcall", album=None,
                     played_at=datetime(2026, 11, 1, 12, tzinfo=UTC)),
        ])
    db_session.add(Share(share_token="t" * 43, user_id=bob.id))
    await db_session.flush()
    bob_id, admin_id = bob.id, admin.id

    resp = await client.delete(f"/auth/admin/users/{bob_id}", headers=_auth(admin.id))

    assert resp.status_code == 204
    db_session.expire_all()
    assert await db_session.get(User, bob_id) is None
    assert await db_session.scalar(
        select(func.count()).select_from(Listen).where(Listen.user_id == bob_id)
    ) == 0
    assert await db_session.scalar(select(func.count()).select_from(Share)) == 0
    assert await db_session.scalar(
        select(func.count()).select_from(Listen).where(Listen.user_id == admin_id)
    ) == 1
    assert COOKIE_NAME not in resp.headers.get("set-cookie", "")


async def test_admin_cannot_delete_themselves_here(api, db_session):
    client, _ = api
    admin, _ = await _users(db_session)
    admin_id = admin.id

    resp = await client.delete(f"/auth/admin/users/{admin_id}", headers=_auth(admin_id))

    assert resp.status_code == 409
    db_session.expire_all()
    assert await db_session.get(User, admin_id) is not None


async def test_deleting_an_unknown_user_is_404(api, db_session):
    client, _ = api
    admin, _ = await _users(db_session)
    resp = await client.delete("/auth/admin/users/999999", headers=_auth(admin.id))
    assert resp.status_code == 404


async def test_allowlist_shows_env_entries_as_fixed_and_old_names_as_ignored(
    api, db_session, env_allowlist
):
    client, _ = api
    admin, _ = await _users(db_session)

    resp = await client.get("/auth/admin/allowlist", headers=_auth(admin.id))

    assert resp.status_code == 200
    body = resp.json()
    assert body["mode"] == "allowlist"
    assert [(e["email"], e["fixed"], e["ignored"]) for e in body["entries"]] == [
        ("Dave@example.test", True, False),
        ("erin@example.test", True, False),
        ("oldname", True, True),
    ]


async def test_added_entries_show_up_and_can_be_removed(api, db_session, env_allowlist):
    client, _ = api
    admin, _ = await _users(db_session)
    headers = _auth(admin.id)

    added = await client.post(
        "/auth/admin/allowlist", json={"email": " Carol@Example.test "}, headers=headers
    )
    assert added.status_code == 201
    assert added.json()["email"] == "Carol@Example.test"
    assert (added.json()["fixed"], added.json()["ignored"]) == (False, False)
    assert added.json()["added_at"] is not None

    listed = (await client.get("/auth/admin/allowlist", headers=headers)).json()["entries"]
    assert [e["email"] for e in listed] == [
        "Carol@Example.test", "Dave@example.test", "erin@example.test", "oldname",
    ]

    removed = await client.delete("/auth/admin/allowlist/carol@example.test", headers=headers)
    assert removed.status_code == 204
    listed = (await client.get("/auth/admin/allowlist", headers=headers)).json()["entries"]
    assert [e["email"] for e in listed] == ["Dave@example.test", "erin@example.test", "oldname"]


@pytest.mark.parametrize("email", ["carol@example.test", "CAROL@EXAMPLE.TEST", "dave@example.test"])
async def test_an_entry_cannot_be_added_twice_in_any_case(api, db_session, env_allowlist, email):
    client, _ = api
    admin, _ = await _users(db_session)
    headers = _auth(admin.id)
    assert (await client.post("/auth/admin/allowlist", json={"email": "Carol@example.test"},
                              headers=headers)).status_code == 201

    resp = await client.post("/auth/admin/allowlist", json={"email": email}, headers=headers)

    assert resp.status_code == 409


@pytest.mark.parametrize("email", ["", "   ", "carol", "carol@", "a b@c.test", "x" * 250 + "@a.test"])
async def test_allowlist_rejects_what_is_not_an_email_address(
    api, db_session, env_allowlist, email
):
    client, _ = api
    admin, _ = await _users(db_session)
    resp = await client.post("/auth/admin/allowlist", json={"email": email},
                             headers=_auth(admin.id))
    assert resp.status_code == 422


async def test_env_entries_cannot_be_removed(api, db_session, env_allowlist):
    client, _ = api
    admin, _ = await _users(db_session)
    for entry in ("DAVE@example.test", "oldname"):
        resp = await client.delete(f"/auth/admin/allowlist/{entry}", headers=_auth(admin.id))
        assert resp.status_code == 409


async def test_removing_an_unknown_entry_is_404(api, db_session, env_allowlist):
    client, _ = api
    admin, _ = await _users(db_session)
    resp = await client.delete(
        "/auth/admin/allowlist/nobody@example.test", headers=_auth(admin.id)
    )
    assert resp.status_code == 404
