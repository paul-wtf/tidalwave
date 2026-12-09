from datetime import UTC, datetime

from sqlalchemy import delete, select

from tidalwave.models.db import Listen, ScrobbleToken, TrackDuration, User


async def test_token_cascade_and_listen_set_null(db_session):
    user = User(lastfm_username="alice", lastfm_session_key="S")
    db_session.add(user)
    await db_session.flush()
    token = ScrobbleToken(user_id=user.id, label="PC", token_hash="a" * 64)
    db_session.add(token)
    await db_session.flush()
    listen = Listen(
        user_id=user.id, track_title="T", artist="A",
        played_at=datetime(2026, 12, 1, tzinfo=UTC), scrobble_token_id=token.id,
    )
    db_session.add(listen)
    await db_session.flush()

    await db_session.execute(delete(ScrobbleToken).where(ScrobbleToken.id == token.id))
    await db_session.refresh(listen)
    assert listen.scrobble_token_id is None

    other = ScrobbleToken(user_id=user.id, label=None, token_hash="b" * 64)
    db_session.add(other)
    await db_session.flush()
    await db_session.execute(delete(User).where(User.id == user.id))
    left = (await db_session.execute(select(ScrobbleToken))).scalars().all()
    assert left == []


def test_scrobble_token_id_is_indexed():
    assert any(
        [c.name for c in index.columns] == ["scrobble_token_id"]
        for index in Listen.__table__.indexes
    )


async def test_sources_asked_defaults_to_empty(db_session):
    row = TrackDuration(artist="A", track_title="T", duration_sec=None)
    db_session.add(row)
    await db_session.flush()
    await db_session.refresh(row)
    assert row.sources_asked == []
