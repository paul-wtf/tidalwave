from datetime import UTC, datetime, timedelta

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.models.db import AlbumArt, AlbumYear, ArtistTags, Listen, TrackDuration
from tidalwave.stats.details import album_detail, artist_detail, track_detail
from tidalwave.stats.habits import listening_habits, taste_evolution
from tidalwave.stats.scope import Scope


async def test_enriched_details_return_tags_year_duration_loved_albums_and_clock(db_session):
    user = await upsert_user_from_session(db_session, "d1", "sk", mode="open", allowlist=[])
    db_session.add_all([
        ArtistTags(artist="Daft Punk", tags=["electronic", "french house", "disco"]),
        AlbumArt(artist="Daft Punk", album="Discovery", image_url="https://img/disc.jpg", track_count=14),
        AlbumArt(artist="Daft Punk", album="Alive 2007", image_url="https://img/alive.jpg", track_count=12),
        AlbumYear(artist="Daft Punk", album="Discovery", year=2001),
        TrackDuration(artist="Daft Punk", track_title="Aerodynamic", duration_sec=212),
        Listen(
            user_id=user.id, artist="Daft Punk", track_title="Aerodynamic",
            album="Discovery", played_at=datetime(2026, 10, 5, 14, 0, tzinfo=UTC),
            duration_sec=212, loved=True,
        ),
        Listen(
            user_id=user.id, artist="Daft Punk", track_title="Aerodynamic",
            album="Alive 2007", played_at=datetime(2026, 10, 6, 18, 0, tzinfo=UTC),
            duration_sec=212, loved=False,
        ),
    ])
    await db_session.flush()
    scope = Scope(user_id=user.id, since=None, until=None, tz="UTC")

    a = await artist_detail(db_session, scope, "Daft Punk")
    assert a is not None
    assert a["tags"] == ["electronic", "french house", "disco"]
    assert a["hours"][14] == 1 and a["hours"][18] == 1
    assert sum(a["weekdays"]) == 2

    al = await album_detail(db_session, scope, "Daft Punk", "Discovery")
    assert al is not None
    assert al["year"] == 2001
    assert al["track_count"] == 14
    assert al["hours"][14] == 1

    tr = await track_detail(db_session, scope, "Daft Punk", "Aerodynamic")
    assert tr is not None
    assert tr["duration_sec"] == 212
    assert tr["loved"] is True
    assert [x["album"] for x in tr["albums"]] == ["Alive 2007", "Discovery"]
    assert tr["hours"][14] == 1 and tr["hours"][18] == 1


async def test_taste_evolution_and_habits(db_session):
    user = await upsert_user_from_session(db_session, "h1", "sk", mode="open", allowlist=[])
    db_session.add_all([
        ArtistTags(artist="Kavinsky", tags=["synthwave", "electronic"]),
        ArtistTags(artist="Daft Punk", tags=["french house"]),
        AlbumYear(artist="Kavinsky", album="OutRun", year=2013),
        AlbumYear(artist="Daft Punk", album="Discovery", year=2001),
    ])
    t0 = datetime(2026, 1, 10, 10, 0, tzinfo=UTC)
    # Session 1: 4 consecutive plays of Nightcall (repeat streak = 4)
    for i in range(4):
        db_session.add(Listen(
            user_id=user.id, artist="Kavinsky", track_title="Nightcall", album="OutRun",
            played_at=t0 + timedelta(minutes=i * 4), duration_sec=240,
        ))
    # Session 2 in February: starts with Nightcall, then Daft Punk (new artist in Feb)
    t1 = datetime(2026, 2, 10, 12, 0, tzinfo=UTC)
    db_session.add_all([
        Listen(user_id=user.id, artist="Kavinsky", track_title="Nightcall", album="OutRun",
               played_at=t1, duration_sec=240),
        Listen(user_id=user.id, artist="Daft Punk", track_title="Aerodynamic", album="Discovery",
               played_at=t1 + timedelta(minutes=5), duration_sec=210),
    ])
    await db_session.flush()
    scope = Scope(user_id=user.id, since=None, until=None, tz="UTC")

    evo = await taste_evolution(db_session, scope, bucket="month")
    assert evo["genres"]["periods"] == ["2026-01-01", "2026-02-01"]
    by_genre = {s["name"]: s["values"] for s in evo["genres"]["series"]}
    assert by_genre["synthwave"] == [4, 1]
    assert by_genre["french house"] == [0, 1]
    by_decade = {s["name"]: s["values"] for s in evo["decades"]["series"]}
    assert by_decade["2010s"] == [4, 1]
    assert by_decade["2000s"] == [0, 1]

    hab = await listening_habits(db_session, scope)
    assert hab["session_count"] == 2
    assert hab["avg_session_tracks"] == 3.0
    assert hab["avg_session_minutes"] > 0
    assert hab["top_openers"][0] == {"track": "Nightcall", "artist": "Kavinsky", "count": 2}
    assert len(hab["repeat_streaks"]) == 1
    assert hab["repeat_streaks"][0]["track"] == "Nightcall"
    assert hab["repeat_streaks"][0]["count"] == 4
    assert hab["monthly_discovery"] == [
        {"month": "2026-01", "new_listens": 4, "total_listens": 4, "rate": 1.0},
        {"month": "2026-02", "new_listens": 1, "total_listens": 2, "rate": 0.5},
    ]
