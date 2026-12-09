import httpx
import pytest
import respx

from tidalwave.deezer.client import AlbumHit, DeezerClient, DeezerRateLimited
from tidalwave.enrich.matching import TrackCandidate

BASE = "https://deezer.test"


@pytest.fixture
async def client():
    async with httpx.AsyncClient() as http:
        yield DeezerClient(http, base_url=BASE + "/", min_interval=0)


@respx.mock
async def test_search_tracks_maps_candidates(client):
    route = respx.get(f"{BASE}/search").respond(json={"data": [
        {"title": "Glass Hour", "duration": 201, "artist": {"name": "Nova Rail"},
         "album": {"title": "Glass Hour"}},
        {"title": "Glass Hour (Live)", "duration": 230, "artist": {"name": "Nova Rail"},
         "album": {"title": "Live 2020"}},
    ]})

    found = await client.search_tracks("Nova Rail, Kite Sun", "Glass Hour (feat. Kite Sun)")

    assert dict(route.calls.last.request.url.params) == {
        "q": 'artist:"Nova Rail" track:"Glass Hour"', "limit": "5",
    }
    assert found == [
        TrackCandidate(title="Glass Hour", artists=("Nova Rail",), albums=("Glass Hour",),
                       length_sec=201, score=100, full_credits=False),
        TrackCandidate(title="Glass Hour (Live)", artists=("Nova Rail",), albums=("Live 2020",),
                       length_sec=230, score=99, full_credits=False),
    ]


@respx.mock
async def test_quotes_in_names_do_not_break_the_query(client):
    route = respx.get(f"{BASE}/search").respond(json={"data": []})
    await client.search_tracks('Nova "Rail"', "Glass")
    assert route.calls.last.request.url.params["q"] == 'artist:"Nova Rail" track:"Glass"'


@respx.mock
async def test_quota_error_raises_rate_limited(client):
    respx.get(f"{BASE}/search").respond(json={"error": {"type": "Exception", "code": 4}})
    with pytest.raises(DeezerRateLimited):
        await client.search_tracks("Nova Rail", "Glass Hour")


@respx.mock
async def test_other_error_returns_empty(client):
    respx.get(f"{BASE}/search").respond(json={"error": {"type": "DataException", "code": 800}})
    assert await client.search_tracks("Nova Rail", "Glass Hour") == []


@respx.mock
async def test_search_albums_maps_cover(client):
    route = respx.get(f"{BASE}/search/album").respond(json={"data": [
        {"title": "Glass Hour", "artist": {"name": "Nova Rail"},
         "cover_medium": "https://cdn.test/250.jpg"},
        {"title": "Other", "artist": {"name": "Nova Rail"}},
    ]})

    hits = await client.search_albums("Nova Rail, Kite Sun", "Glass Hour")

    assert route.calls.last.request.url.params["q"] == 'artist:"Nova Rail" album:"Glass Hour"'
    assert hits == [
        AlbumHit(title="Glass Hour", artist="Nova Rail", cover_url="https://cdn.test/250.jpg"),
        AlbumHit(title="Other", artist="Nova Rail", cover_url=None),
    ]


@respx.mock
async def test_server_errors_raise(client):
    respx.get(f"{BASE}/search").respond(502)
    with pytest.raises(httpx.HTTPStatusError):
        await client.search_tracks("Nova Rail", "Glass Hour")
