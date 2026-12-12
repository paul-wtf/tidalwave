from seed import add_user
from tidalwave.models.db import User


async def test_delete_account_removes_the_user(db_session):
    from tidalwave.auth.service import delete_account

    alice = await add_user(db_session, "alice")
    alice_id = alice.id

    await delete_account(db_session, alice)

    db_session.expire_all()
    assert await db_session.get(User, alice_id) is None
