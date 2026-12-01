from datetime import UTC, datetime

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.models.db import ArtistTags, Listen
from tidalwave.stats.genres import genres
from tidalwave.stats.insights import on_this_day
from tidalwave.stats.queries import recent_listens, top_albums, top_artists, top_tracks
from tidalwave.stats.race import artist_race
from tidalwave.stats.scope import Scope
from tidalwave.stats.year import year_in_review, year_scope


def _d(*args: int) -> datetime:
    return datetime(*args, tzinfo=UTC)


def _scope(user, tz: str = "UTC", since=None, until=None) -> Scope:
    return Scope(user_id=user.id, tz=tz, since=since, until=until)


async def _add(db_session, user_id: int, rows: list[dict]) -> None:
    db_session.add_all([Listen(user_id=user_id, **r) for r in rows])
    await db_session.flush()


async def test_recent_cursor_pagination_breaks_timestamp_ties(db_session):
    user = await upsert_user_from_session(db_session, "cursor_u", "sk", mode="open", allowlist=[])
    t = _d(2025, 6, 1, 12, 0)
    await _add(
        db_session,
        user.id,
        [
            {"artist": "A", "track_title": "first", "album": None, "played_at": _d(2025, 6, 1, 11, 0)},
            {"artist": "A", "track_title": "tie-1", "album": None, "played_at": t},
            {"artist": "A", "track_title": "tie-2", "album": None, "played_at": t},
            {"artist": "A", "track_title": "latest", "album": None, "played_at": _d(2025, 6, 1, 13, 0)},
        ],
    )
    scope = _scope(user)
    page1 = await recent_listens(db_session, scope, limit=2)
    assert len(page1) == 2
    assert page1[0]["track"] == "latest"
    cursor = page1[-1]
    page2 = await recent_listens(
        db_session,
        scope,
        limit=2,
        before_played_at=datetime.fromisoformat(cursor["played_at"]),
        before_id=cursor["id"],
    )
    seen = [r["track"] for r in page1 + page2]
    assert len(seen) == 4
    assert set(seen) == {"first", "tie-1", "tie-2", "latest"}


async def test_recent_filters_by_source_and_escaped_query(db_session):
    user = await upsert_user_from_session(db_session, "filter_u", "sk", mode="open", allowlist=[])
    await _add(
        db_session,
        user.id,
        [
            {
                "artist": "Daft Punk",
                "track_title": "100% Pure",
                "album": "Discovery",
                "played_at": _d(2025, 6, 1, 12, 0),
                "source": "spotify",
                "duration_sec": 210,
            },
            {
                "artist": "Daft Punk",
                "track_title": "1000 Miles",
                "album": "Discovery",
                "played_at": _d(2025, 6, 1, 12, 5),
                "source": "lastfm",
                "duration_sec": 180,
            },
            {
                "artist": "Kavinsky",
                "track_title": "Nightcall",
                "album": "OutRun",
                "played_at": _d(2025, 6, 1, 12, 10),
                "source": "listenbrainz",
                "duration_sec": 258,
            },
        ],
    )
    scope = _scope(user)
    sp = await recent_listens(db_session, scope, source="spotify")
    assert [r["track"] for r in sp] == ["100% Pure"]
    assert sp[0]["source"] == "spotify"
    assert sp[0]["duration_sec"] == 210

    pct = await recent_listens(db_session, scope, q="100%")
    assert [r["track"] for r in pct] == ["100% Pure"]

    album_hit = await recent_listens(db_session, scope, q="outrun")
    assert [r["track"] for r in album_hit] == ["Nightcall"]


async def test_sort_by_time_ranks_longer_tracks_artists_albums_genres_race_and_year(db_session):
    user = await upsert_user_from_session(db_session, "time_u", "sk", mode="open", allowlist=[])
    await _add(
        db_session,
        user.id,
        [
            # ShortArtist: 3 plays * 60s = 180s
            {
                "artist": "ShortArtist",
                "track_title": "Jingle",
                "album": "Mini",
                "played_at": _d(2025, 2, 1, 10, 0),
                "duration_sec": 60,
            },
            {
                "artist": "ShortArtist",
                "track_title": "Jingle",
                "album": "Mini",
                "played_at": _d(2025, 2, 1, 10, 5),
                "duration_sec": 60,
            },
            {
                "artist": "ShortArtist",
                "track_title": "Jingle",
                "album": "Mini",
                "played_at": _d(2025, 2, 1, 10, 10),
                "duration_sec": 60,
            },
            # LongArtist: 1 play * 1200s = 1200s
            {
                "artist": "LongArtist",
                "track_title": "Symphony",
                "album": "Opus",
                "played_at": _d(2025, 2, 2, 10, 0),
                "duration_sec": 1200,
            },
        ],
    )
    db_session.add_all(
        [
            ArtistTags(artist="ShortArtist", tags=["pop"]),
            ArtistTags(artist="LongArtist", tags=["post-rock"]),
        ]
    )
    await db_session.flush()
    scope = _scope(user)

    assert [r["artist"] for r in await top_artists(db_session, scope, sort="listens")] == [
        "ShortArtist",
        "LongArtist",
    ]
    by_time = await top_artists(db_session, scope, sort="time")
    assert [(r["artist"], r["seconds"]) for r in by_time] == [
        ("LongArtist", 1200),
        ("ShortArtist", 180),
    ]

    tracks_time = await top_tracks(db_session, scope, sort="time")
    assert [(r["track"], r["seconds"]) for r in tracks_time] == [("Symphony", 1200), ("Jingle", 180)]

    albums_time = await top_albums(db_session, scope, sort="time")
    assert [(r["album"], r["seconds"]) for r in albums_time] == [("Opus", 1200), ("Mini", 180)]

    genres_time = await genres(db_session, scope, sort="time")
    assert [(g["genre"], g["seconds"]) for g in genres_time["genres"]] == [
        ("post-rock", 1200),
        ("pop", 180),
    ]

    race_time = await artist_race(db_session, scope, bucket="day", sort="time")
    assert race_time["sort"] == "time"
    assert race_time["artists"][0]["artist"] == "LongArtist"
    assert race_time["artists"][0]["totals"] == [0, 1200]

    yscope = year_scope(scope, 2025)
    assert yscope is not None
    y_time = await year_in_review(db_session, yscope, 2025, compare=False, sort="time")
    assert y_time["top_artists"][0]["artist"] == "LongArtist"
    assert y_time["months"][1]["top_artist"] == "LongArtist"


async def test_on_this_day_includes_iso_date(db_session):
    user = await upsert_user_from_session(db_session, "otd_u", "sk", mode="open", allowlist=[])
    await _add(
        db_session,
        user.id,
        [
            {
                "artist": "Daft Punk",
                "track_title": "Veridis Quo",
                "album": "Discovery",
                "played_at": _d(2024, 6, 15, 14, 0),
            }
        ],
    )
    rows = await on_this_day(db_session, _scope(user), now=_d(2025, 6, 15, 12, 0))
    assert len(rows) == 1
    assert rows[0]["year"] == 2024
    assert rows[0]["date"] == "2024-06-15"


async def test_routes_expose_recent_filters_and_time_sort(api, db_session):
    client, _ = api
    user = await upsert_user_from_session(db_session, "route_u", "sk", mode="open", allowlist=[])
    await _add(
        db_session,
        user.id,
        [
            {
                "artist": "Short",
                "track_title": "S1",
                "album": "A1",
                "played_at": _d(2025, 3, 1, 10, 0),
                "duration_sec": 30,
                "source": "lastfm",
            },
            {
                "artist": "Short",
                "track_title": "S2",
                "album": "A1",
                "played_at": _d(2025, 3, 1, 10, 5),
                "duration_sec": 30,
                "source": "lastfm",
            },
            {
                "artist": "Long",
                "track_title": "Epic",
                "album": "Big",
                "played_at": _d(2025, 3, 2, 10, 0),
                "duration_sec": 900,
                "source": "spotify",
            },
        ],
    )
    headers = {"Cookie": f"{COOKIE_NAME}={SessionCodec('test-secret').encode(user.id)}"}

    recent = await client.get(
        "/stats/recent", params={"source": "spotify", "q": "epic"}, headers=headers
    )
    assert recent.status_code == 200
    assert [r["track"] for r in recent.json()] == ["Epic"]

    artists = await client.get("/stats/top-artists", params={"sort": "time"}, headers=headers)
    assert artists.status_code == 200
    assert artists.json()[0]["artist"] == "Long"

    year = await client.get("/stats/year/2025", params={"sort": "time"}, headers=headers)
    assert year.status_code == 200
    assert year.json()["top_artists"][0]["artist"] == "Long"
