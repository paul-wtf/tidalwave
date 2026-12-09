from datetime import UTC, datetime

from tidalwave.auth.service import upsert_user_from_session
from tidalwave.auth.session import COOKIE_NAME, SessionCodec
from tidalwave.deps import get_lastfm_client
from tidalwave.lastfm.client import LastfmError, RecentTracksPage
from tidalwave.models.db import ArtistTags, ComparePair, Listen
from tidalwave.models.domain import Scrobble
from tidalwave.routes import auth as auth_routes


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


async def test_sync_reports_unavailable_and_skips_lastfm_afterwards(api, db_session, monkeypatch):
    client, app = api
    auth_routes._last_manual_sync.clear()
    user = await upsert_user_from_session(db_session, "syncer", "sk", mode="open", allowlist=[])
    calls: list[str] = []

    class _ProRequired:
        async def get_recent_tracks(self, username, **kwargs):
            calls.append(username)
            raise LastfmError(33, "Pro Required")

    app.dependency_overrides[get_lastfm_client] = lambda: _ProRequired()

    first = await client.post("/auth/sync", headers=_auth(user.id))
    assert first.status_code == 200
    assert first.json()["sync_status"] == "unavailable"
    assert first.json()["added"] == 0
    assert user.disconnected is False

    auth_routes._last_manual_sync.clear()
    second = await client.post("/auth/sync", headers=_auth(user.id))
    assert second.json()["sync_status"] == "unavailable"
    assert calls == ["syncer"]


async def test_manual_sync_endpoint_ingests_and_enforces_cooldown(api, db_session):
    client, app = api
    auth_routes._last_manual_sync.clear()
    user = await upsert_user_from_session(db_session, "syncer", "sk", mode="open", allowlist=[])

    class _FakeLastfm:
        async def get_recent_tracks(self, username, **kwargs):
            return RecentTracksPage(
                scrobbles=(
                    Scrobble(
                        artist="Kavinsky",
                        track_title="Nightcall",
                        album="OutRun",
                        played_at=datetime(2026, 10, 1, 12, 0, tzinfo=UTC),
                    ),
                ),
                page=1,
                total_pages=1,
            )

    app.dependency_overrides[get_lastfm_client] = lambda: _FakeLastfm()

    r1 = await client.post("/auth/sync", headers=_auth(user.id))
    assert r1.status_code == 200
    assert r1.json()["added"] == 1
    assert r1.json()["sync_status"] == "ok"

    r2 = await client.post("/auth/sync", headers=_auth(user.id))
    assert r2.status_code == 429
    assert int(r2.headers["retry-after"]) >= 1
