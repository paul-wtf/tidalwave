from datetime import UTC, datetime

from sqlalchemy import select

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.ingest.repository import upsert_listens
from tidalwave.models.db import Listen
from tidalwave.models.domain import Scrobble
from tidalwave.spellings.service import (
    album_alias_map,
    album_suggestions,
    list_album_merges,
    list_track_merges,
    merge_albums,
    merge_tracks,
    track_alias_map,
    track_suggestions,
    unmerge_album,
    unmerge_track,
)


async def test_album_merge_suggestions_merge_and_unmerge(db_session):
    user = await upsert_user_from_session(db_session, "m1", "sk", mode="open", allowlist=[])
    await upsert_listens(db_session, user.id, [
        Scrobble(artist="Daft Punk", track_title="One More Time", album="Discovery",
                 played_at=datetime(2026, 1, 1, 10, 0, tzinfo=UTC)),
        Scrobble(artist="Daft Punk", track_title="Aerodynamic", album="Discovery",
                 played_at=datetime(2026, 1, 1, 10, 5, tzinfo=UTC)),
        Scrobble(artist="Daft Punk", track_title="Digital Love", album="Discovery (Deluxe Edition)",
                 played_at=datetime(2026, 1, 1, 10, 10, tzinfo=UTC)),
    ])

    sugg = await album_suggestions(db_session, user.id)
    assert len(sugg) == 1
    assert sugg[0]["artist"] == "Daft Punk"
    assert [n["name"] for n in sugg[0]["names"]] == ["Discovery", "Discovery (Deluxe Edition)"]

    await merge_albums(db_session, user.id, "Daft Punk", "Discovery", ["Discovery (Deluxe Edition)"])
    assert await album_suggestions(db_session, user.id) == []
    merges = await list_album_merges(db_session, user.id)
    assert len(merges) == 1 and merges[0]["canonical"] == "Discovery"

    albums = (
        await db_session.execute(
            select(Listen.album, Listen.album_raw).where(Listen.user_id == user.id)
        )
    ).all()
    assert all(a == "Discovery" for a, _ in albums)
    assert any(raw == "Discovery (Deluxe Edition)" for _, raw in albums)

    # New scrobbles use the saved album alias
    amap = await album_alias_map(db_session, user.id)
    await upsert_listens(
        db_session, user.id,
        [Scrobble(artist="Daft Punk", track_title="Harder Better", album="Discovery (Deluxe Edition)",
                  played_at=datetime(2026, 1, 2, 10, 0, tzinfo=UTC))],
        album_aliases=amap,
    )
    latest = (
        await db_session.execute(
            select(Listen).where(Listen.user_id == user.id, Listen.track_title == "Harder Better")
        )
    ).scalar_one()
    assert latest.album == "Discovery"
    assert latest.album_raw == "Discovery (Deluxe Edition)"

    removed = await unmerge_album(db_session, user.id, "Daft Punk", "Discovery")
    assert removed == 1
    assert await list_album_merges(db_session, user.id) == []


async def test_track_merge_suggestions_merge_and_unmerge(db_session):
    user = await upsert_user_from_session(db_session, "m2", "sk", mode="open", allowlist=[])
    await upsert_listens(db_session, user.id, [
        Scrobble(artist="Queen", track_title="Bohemian Rhapsody", album="A Night at the Opera",
                 played_at=datetime(2026, 1, 1, 10, 0, tzinfo=UTC)),
        Scrobble(artist="Queen", track_title="Bohemian Rhapsody - Remastered 2011",
                 album="A Night at the Opera",
                 played_at=datetime(2026, 1, 1, 10, 10, tzinfo=UTC)),
    ])

    sugg = await track_suggestions(db_session, user.id)
    assert len(sugg) == 1
    assert sugg[0]["artist"] == "Queen"

    await merge_tracks(
        db_session, user.id, "Queen", "Bohemian Rhapsody",
        ["Bohemian Rhapsody - Remastered 2011"],
    )
    assert await track_suggestions(db_session, user.id) == []
    merges = await list_track_merges(db_session, user.id)
    assert len(merges) == 1 and merges[0]["canonical"] == "Bohemian Rhapsody"

    tmap = await track_alias_map(db_session, user.id)
    await upsert_listens(
        db_session, user.id,
        [Scrobble(artist="Queen", track_title="Bohemian Rhapsody - Remastered 2011",
                  album="A Night at the Opera",
                  played_at=datetime(2026, 1, 2, 10, 0, tzinfo=UTC))],
        track_aliases=tmap,
    )
    titles = (
        await db_session.execute(
            select(Listen.track_title, Listen.track_title_raw).where(Listen.user_id == user.id)
        )
    ).all()
    assert all(t == "Bohemian Rhapsody" for t, _ in titles)
    assert sum(1 for _, raw in titles if raw == "Bohemian Rhapsody - Remastered 2011") == 2

    removed = await unmerge_track(db_session, user.id, "Queen", "Bohemian Rhapsody")
    assert removed == 1
    assert await list_track_merges(db_session, user.id) == []
