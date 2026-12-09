import hashlib
import uuid
from datetime import UTC, datetime

from sqlalchemy import select

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.models.db import Listen, ScrobbleToken
from tidalwave.scrobble.tokens import (
    authenticate,
    create_token,
    delete_token,
    list_tokens,
    token_from_request,
)


async def _user(db_session, name="alice"):
    return await upsert_user_from_session(db_session, name, "sk", mode="open", allowlist=[])


async def test_create_returns_token_once_and_stores_hash(db_session):
    user = await _user(db_session)
    row, token = await create_token(db_session, user.id, "PC")

    assert str(uuid.UUID(token)) == token
    stored = (await db_session.execute(select(ScrobbleToken))).scalar_one()
    assert stored.token_hash == hashlib.sha256(token.encode()).hexdigest()
    assert token not in {stored.token_hash, stored.label}
    assert (row.id, row.label) == (stored.id, "PC")


async def test_authenticate_finds_user_and_rejects_unknown_and_empty(db_session):
    user = await _user(db_session)
    _, token = await create_token(db_session, user.id, None)

    found = await authenticate(db_session, token)
    assert found is not None and found[0].id == user.id
    assert await authenticate(db_session, str(uuid.uuid4())) is None
    assert await authenticate(db_session, "") is None
    assert await authenticate(db_session, None) is None


def test_token_from_request_accepts_both_scheme_spellings_and_query():
    assert token_from_request("Token abc", None) == "abc"
    assert token_from_request("token abc", None) == "abc"
    assert token_from_request("TOKEN  abc ", None) == "abc"
    assert token_from_request(None, "abc") == "abc"
    assert token_from_request("Bearer abc", None) is None
    assert token_from_request(None, None) is None


async def test_list_is_newest_first_and_only_own(db_session):
    alice = await _user(db_session, "alice")
    bob = await _user(db_session, "bob")
    first, _ = await create_token(db_session, alice.id, "one")
    second, _ = await create_token(db_session, alice.id, "two")
    await create_token(db_session, bob.id, "bob's")
    first.created_at = datetime(2026, 1, 1, tzinfo=UTC)
    await db_session.flush()

    assert [t.label for t in await list_tokens(db_session, alice.id)] == ["two", "one"]
    assert second in await list_tokens(db_session, alice.id)


async def test_cannot_delete_someone_elses_token(db_session):
    alice = await _user(db_session, "alice")
    bob = await _user(db_session, "bob")
    row, _ = await create_token(db_session, alice.id, None)

    assert await delete_token(db_session, bob.id, row.id) is False
    assert await delete_token(db_session, alice.id, row.id) is True
    assert await list_tokens(db_session, alice.id) == []


async def test_deleted_token_is_rejected_and_listens_stay(db_session):
    user = await _user(db_session)
    row, token = await create_token(db_session, user.id, None)
    listen = Listen(user_id=user.id, artist="A", track_title="T",
                    played_at=datetime(2026, 12, 2, tzinfo=UTC), scrobble_token_id=row.id,
                    source="scrobble")
    db_session.add(listen)
    await db_session.flush()

    await delete_token(db_session, user.id, row.id)

    assert await authenticate(db_session, token) is None
    await db_session.refresh(listen)
    assert listen.scrobble_token_id is None
