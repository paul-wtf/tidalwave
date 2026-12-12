from datetime import UTC, datetime

import pytest
from sqlalchemy import select

from tidalwave.auth.profiles import (
    NameTaken,
    TidalIdInUse,
    attach_tidal,
    create_profile,
    is_empty,
    profile_for_tidal_id,
    rename,
    suggest_name,
    valid_name,
)
from tidalwave.models.db import Import, Listen, ScrobbleToken, Share, User


@pytest.mark.parametrize("name", ["ab", "a.b-c_d", "A" * 30, "Listener42"])
def test_valid_names(name):
    assert valid_name(name)


@pytest.mark.parametrize("name", ["a", "A" * 31, "a b", "ä", "", "a/b"])
def test_invalid_names(name):
    assert not valid_name(name)


@pytest.mark.parametrize(("first", "suggested"), [
    ("Ada Lovelace", "Ada_Lovelace"),
    ("Zoë", "Zo"),
    (None, "listener"),
    ("", "listener"),
    ("X", "X_"),
    ("A" * 40, "A" * 30),
    ("éé", "listener"),
])
def test_suggest_name(first, suggested):
    assert suggest_name(first) == suggested
    assert valid_name(suggested)


async def test_the_first_profile_is_admin(db_session):
    first = await create_profile(db_session, username="alice", tidal_user_id="1")
    second = await create_profile(db_session, username="bob", tidal_user_id=None)
    assert (first.is_admin, second.is_admin) == (True, False)
    assert await profile_for_tidal_id(db_session, "1") == first
    assert await profile_for_tidal_id(db_session, "2") is None


async def test_names_are_unique_without_regard_to_case(db_session):
    await create_profile(db_session, username="alice", tidal_user_id=None)
    with pytest.raises(NameTaken):
        await create_profile(db_session, username="ALICE", tidal_user_id=None)
    with pytest.raises(ValueError):
        await create_profile(db_session, username="a", tidal_user_id=None)


async def test_rename(db_session):
    alice = await create_profile(db_session, username="alice", tidal_user_id=None)
    await create_profile(db_session, username="bob", tidal_user_id=None)
    await rename(db_session, alice, "Alice")
    assert alice.username == "Alice"
    with pytest.raises(NameTaken):
        await rename(db_session, alice, "BOB")
    with pytest.raises(ValueError):
        await rename(db_session, alice, "a b")
    assert alice.username == "Alice"


async def test_attach_sets_the_id_and_repeating_it_is_harmless(db_session):
    alice = await create_profile(db_session, username="alice", tidal_user_id=None)
    await attach_tidal(db_session, alice, "7")
    await attach_tidal(db_session, alice, "7")
    assert alice.tidal_user_id == "7"


async def test_attach_takes_the_id_from_an_empty_profile_and_deletes_it(db_session):
    old = await create_profile(db_session, username="old", tidal_user_id=None)
    fresh = await create_profile(db_session, username="fresh", tidal_user_id="7")
    fresh_id = fresh.id
    assert await is_empty(db_session, fresh_id)

    await attach_tidal(db_session, old, "7")

    assert old.tidal_user_id == "7"
    assert (await db_session.execute(select(User).where(User.id == fresh_id))).first() is None


def _listen(user_id):
    return Listen(user_id=user_id, artist="A", track_title="T",
                  played_at=datetime(2026, 12, 1, tzinfo=UTC), source="scrobble")


def _token(user_id):
    return ScrobbleToken(user_id=user_id, label="pc", token_hash="h" * 64)


def _share(user_id):
    return Share(user_id=user_id, share_token="S" * 43)


def _import(user_id):
    return Import(user_id=user_id, filename="x.zip", source="spotify", status="done")


@pytest.mark.parametrize("data", [_listen, _token, _share, _import])
async def test_attach_refuses_an_id_on_a_profile_with_data(db_session, data):
    old = await create_profile(db_session, username="old", tidal_user_id=None)
    other = await create_profile(db_session, username="other", tidal_user_id="7")
    db_session.add(data(other.id))
    await db_session.flush()
    assert not await is_empty(db_session, other.id)

    with pytest.raises(TidalIdInUse):
        await attach_tidal(db_session, old, "7")
    assert old.tidal_user_id is None
    assert other.tidal_user_id == "7"
