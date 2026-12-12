from datetime import UTC, datetime

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.models.db import ArtistTags, ComparePair, Listen


def _auth(user_id: int) -> dict[str, str]:
    token = SessionCodec("test-secret").encode(user_id)
    return {"Cookie": f"{COOKIE_NAME}={token}"}


async def test_compare_returns_shared_tracks_albums_genres_and_clock(api, db_session):
    client, _ = api
    alice = await upsert_user_from_session(db_session, "cmp_a", "sk", mode="open", allowlist=[])
    bob = await upsert_user_from_session(db_session, "cmp_b", "sk", mode="open", allowlist=[])
    low, high = sorted((alice.id, bob.id))
    pair = ComparePair(low_user_id=low, high_user_id=high)
    db_session.add(pair)
    db_session.add_all([
        ArtistTags(artist="Daft Punk", tags=["electronic", "french house"]),
        Listen(user_id=alice.id, artist="Daft Punk", track_title="Aerodynamic",
               album="Discovery", played_at=datetime(2026, 10, 1, 9, 0, tzinfo=UTC)),
        Listen(user_id=bob.id, artist="Daft Punk", track_title="Aerodynamic (Remastered)",
               album="Discovery (Deluxe)", played_at=datetime(2026, 10, 1, 21, 0, tzinfo=UTC)),
    ])
    await db_session.flush()

    resp = await client.get(f"/comparisons/{pair.id}", headers=_auth(alice.id))
    assert resp.status_code == 200
    body = resp.json()
    assert body["shared_tracks"] == [
        {"track": "Aerodynamic", "artist": "Daft Punk", "you": 1, "partner": 1}
    ]
    assert body["shared_albums"] == [
        {"album": "Discovery", "artist": "Daft Punk", "you": 1, "partner": 1}
    ]
    assert {g["genre"] for g in body["shared_genres"]} == {"electronic", "french house"}
    assert body["clock"]["you"][9] == 1
    assert body["clock"]["partner"][21] == 1
