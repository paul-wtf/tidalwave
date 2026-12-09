from datetime import UTC, datetime, timedelta

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.models.db import Listen
from tidalwave.scrobble.dedup import PlayKey, covered

T0 = datetime(2026, 12, 1, tzinfo=UTC)


async def test_merged_track_spelling_still_matches_the_same_play(db_session):
    user = await upsert_user_from_session(db_session, "bob", "sk", mode="open", allowlist=[])
    db_session.add(Listen(user_id=user.id, artist="Nova Rail", track_title="Glass Hours",
                          track_title_raw="Glas Hour", played_at=T0, source="scrobble"))
    await db_session.flush()
    play = PlayKey("Nova Rail", "Nova Rail", "Glas Hour", T0 + timedelta(seconds=5))

    assert await covered(db_session, user.id, [play]) == {0}


async def test_more_plays_than_one_statement_can_bind(db_session):
    user = await upsert_user_from_session(db_session, "alice", "sk", mode="open", allowlist=[])
    db_session.add(Listen(user_id=user.id, artist="Nova Rail", track_title="Glass Hour",
                          played_at=T0 + timedelta(minutes=17000 * 4), source="scrobble"))
    await db_session.flush()
    plays = [
        PlayKey("Nova Rail", "Nova Rail", "Glass Hour", T0 + timedelta(minutes=4 * i))
        for i in range(17001)
    ]

    assert await covered(db_session, user.id, plays, only_source="scrobble") == {17000}
