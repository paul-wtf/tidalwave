import httpx
import pytest
import respx

from tidalwave.enrich.matching import TrackCandidate
from tidalwave.musicbrainz.client import (
    MusicBrainzBusy,
    MusicBrainzClient,
    MusicBrainzRateLimited,
    ReleaseGroupHit,
)

BASE = "https://mb.test/ws/2"
RELEASE = "0c0f9ff9-0b07-4d12-8978-6522601eca9d"
TRACK = "e077bfa8-c27c-4d9c-9416-2bf6ee4168b4"


@pytest.fixture
async def client():
    async with httpx.AsyncClient() as http:
        yield MusicBrainzClient(http, base_url=BASE + "/", min_interval=0)


@respx.mock
async def test_release_year_prefers_the_first_release_of_the_release_group(client):
    route = respx.get(f"{BASE}/release/{RELEASE}").respond(json={
        "id": RELEASE, "title": "Streetlights", "date": "2001-10-16",
        "release-group": {"id": "x", "first-release-date": "1974"},
    })

    assert await client.release_year(RELEASE) == 1974
    request = route.calls.last.request
    assert dict(request.url.params) == {"fmt": "json", "inc": "release-groups"}
    assert request.headers["user-agent"].startswith("tidalwave/")
    assert "https://github.com/paul-wtf/tidalwave" in request.headers["user-agent"]


@respx.mock
async def test_release_year_falls_back_to_the_release_date(client):
    respx.get(f"{BASE}/release/{RELEASE}").respond(json={
        "date": "1998-03-17", "release-group": {"first-release-date": ""},
    })
    assert await client.release_year(RELEASE) == 1998


@respx.mock
async def test_release_year_is_none_without_any_date(client):
    respx.get(f"{BASE}/release/{RELEASE}").respond(json={"date": "", "release-group": {}})
    assert await client.release_year(RELEASE) is None


@respx.mock
@pytest.mark.parametrize("status", [400, 404])
async def test_release_year_is_none_for_an_id_musicbrainz_does_not_know(client, status):
    respx.get(f"{BASE}/release/{RELEASE}").respond(status, json={"error": "Not Found"})
    assert await client.release_year(RELEASE) is None


@respx.mock
async def test_track_release_year_takes_the_earliest_release_holding_the_track(client):
    route = respx.get(f"{BASE}/release").respond(json={"releases": [
        {"date": "2018-12-26", "release-group": {"first-release-date": "1977-09-29"}},
        {"date": "1975", "release-group": {}},
        {"date": "", "release-group": {}},
    ]})

    assert await client.track_release_year(TRACK) == 1975
    assert dict(route.calls.last.request.url.params) == {
        "track": TRACK, "fmt": "json", "inc": "release-groups",
    }


@respx.mock
async def test_track_release_year_is_none_without_releases(client):
    respx.get(f"{BASE}/release").respond(json={"releases": []})
    assert await client.track_release_year(TRACK) is None
    respx.get(f"{BASE}/release").respond(404, json={"error": "Not Found"})
    assert await client.track_release_year(TRACK) is None


@respx.mock
async def test_a_503_is_reported_as_rate_limiting(client):
    respx.get(f"{BASE}/release/{RELEASE}").respond(503, json={"error": "rate limited"})
    with pytest.raises(MusicBrainzRateLimited):
        await client.release_year(RELEASE)


@respx.mock
async def test_other_failures_raise(client):
    respx.get(f"{BASE}/release/{RELEASE}").respond(500)
    with pytest.raises(httpx.HTTPStatusError):
        await client.release_year(RELEASE)


@respx.mock
async def test_requests_keep_the_minimum_interval(monkeypatch):
    respx.get(f"{BASE}/release/{RELEASE}").respond(json={"date": "1998"})
    clock = {"now": 100.0}
    slept: list[float] = []

    async def fake_sleep(seconds):
        slept.append(seconds)
        clock["now"] += seconds

    monkeypatch.setattr("tidalwave.musicbrainz.client.asyncio.sleep", fake_sleep)
    monkeypatch.setattr("tidalwave.musicbrainz.client.time.monotonic", lambda: clock["now"])
    async with httpx.AsyncClient() as http:
        client = MusicBrainzClient(http, base_url=BASE, min_interval=1.1)
        await client.release_year(RELEASE)
        clock["now"] += 0.4
        await client.release_year(RELEASE)
    assert slept == [pytest.approx(0.7)]


@respx.mock
async def test_requests_follow_redirects_of_merged_ids(client):
    old = "11111111-1111-1111-1111-111111111111"
    respx.get(f"{BASE}/release/{old}").respond(
        301, headers={"Location": f"{BASE}/release/{RELEASE}?fmt=json&inc=release-groups"}
    )
    respx.get(f"{BASE}/release/{RELEASE}").respond(json={"date": "2004"})
    assert await client.release_year(old) == 2004


@respx.mock
async def test_search_recordings_maps_candidates_and_builds_query(client):
    route = respx.get(f"{BASE}/recording").respond(json={"recordings": [{
        "title": "Glass Hour", "score": 97, "length": 201480,
        "artist-credit": [{"name": "Nova Rail", "joinphrase": " & "}, {"name": "Kite Sun"}],
        "releases": [{"title": "Glass Hour"}, {"title": "Night Drives"}],
    }, {"title": "Glass Hour", "score": 60, "artist-credit": [{"name": "Nova Rail"}]}]})

    found = await client.search_recordings("Nova Rail, Kite Sun", "Glass Hour (feat. Kite Sun)")

    params = dict(route.calls.last.request.url.params)
    assert params == {
        "query": 'recording:"Glass Hour" AND artist:"Nova Rail"', "limit": "5", "fmt": "json",
    }
    assert found == [
        TrackCandidate(
            title="Glass Hour", artists=("Nova Rail", "Kite Sun"),
            albums=("Glass Hour", "Night Drives"), length_sec=201, score=97, full_credits=True,
        ),
        TrackCandidate(
            title="Glass Hour", artists=("Nova Rail",), albums=(), length_sec=None, score=60,
            full_credits=True,
        ),
    ]


@respx.mock
async def test_search_escapes_lucene_syntax(client):
    route = respx.get(f"{BASE}/recording").respond(json={"recordings": []})
    await client.search_recordings('AC/DC', 'Who? "Me": (Live)!')
    assert route.calls.last.request.url.params["query"] == (
        'recording:"Who\\? \\"Me\\"\\: \\(Live\\)\\!" AND artist:"AC\\/DC"'
    )


@respx.mock
async def test_search_release_groups_maps_hits(client):
    route = respx.get(f"{BASE}/release-group").respond(json={"release-groups": [{
        "id": "rg-1", "title": "Glass Hour", "score": 100,
        "artist-credit": [{"name": "Nova Rail"}],
        "releases": [{"id": "rel-1"}, {"id": "rel-2"}],
    }]})

    hits = await client.search_release_groups("Nova Rail, Kite Sun", "Glass Hour (Deluxe)")

    assert route.calls.last.request.url.params["query"] == (
        'releasegroup:"Glass Hour \\(Deluxe\\)" AND artist:"Nova Rail"'
    )
    assert hits == [ReleaseGroupHit(
        id="rg-1", title="Glass Hour", artists=("Nova Rail",), release_id="rel-1",
    )]


@respx.mock
async def test_artist_genres_scales_counts(client):
    respx.get(f"{BASE}/artist").respond(json={"artists": [
        {"id": "a-2", "name": "Nova Rails", "score": 100},
        {"id": "a-1", "name": "Nova Rail", "score": 90},
    ]})
    lookup = respx.get(f"{BASE}/artist/a-1").respond(json={
        "genres": [{"name": "hardstyle", "count": 4}, {"name": "edm", "count": 2},
                   {"name": "rawstyle", "count": 1}],
        "tags": [{"name": "ignored", "count": 9}],
    })

    assert await client.artist_genres("Nova Rail") == [
        ("hardstyle", 100), ("edm", 50), ("rawstyle", 25),
    ]
    assert lookup.calls.last.request.url.params["inc"] == "genres tags"


@respx.mock
async def test_artist_genres_falls_back_to_tags(client):
    respx.get(f"{BASE}/artist").respond(json={"artists": [{"id": "a-1", "name": "Nova Rail"}]})
    respx.get(f"{BASE}/artist/a-1").respond(json={
        "genres": [], "tags": [{"name": "synthwave", "count": 3}],
    })
    assert await client.artist_genres("Nova Rail") == [("synthwave", 100)]


@respx.mock
async def test_artist_genres_none_without_exact_name(client):
    respx.get(f"{BASE}/artist").respond(json={"artists": [{"id": "a-2", "name": "Nova Rails"}]})
    assert await client.artist_genres("Nova Rail") is None


@respx.mock
async def test_search_503_raises_rate_limited(client, monkeypatch):
    monkeypatch.setattr("tidalwave.musicbrainz.client.asyncio.sleep", _no_sleep)
    respx.get(f"{BASE}/recording").respond(503)
    with pytest.raises(MusicBrainzRateLimited):
        await client.search_recordings("Nova Rail", "Glass Hour")


async def _no_sleep(seconds):
    return None


@respx.mock
async def test_a_short_retry_after_is_waited_out(client, monkeypatch):
    slept: list[float] = []

    async def fake_sleep(seconds):
        slept.append(seconds)

    monkeypatch.setattr("tidalwave.musicbrainz.client.asyncio.sleep", fake_sleep)
    route = respx.get(f"{BASE}/recording")
    route.side_effect = [
        httpx.Response(503, headers={"Retry-After": "1"}, json={"error": "busy"}),
        httpx.Response(503, headers={"Retry-After": "2"}, json={"error": "busy"}),
        httpx.Response(200, json={"recordings": [
            {"title": "Glass Hour", "score": 100, "length": 200000,
             "artist-credit": [{"name": "Nova Rail"}], "releases": []},
        ]}),
    ]

    found = await client.search_recordings("Nova Rail", "Glass Hour")

    assert [c.length_sec for c in found] == [200]
    assert slept == [1, 2]


@respx.mock
async def test_busy_answers_wait_longer_each_time_and_end_as_busy(client, monkeypatch):
    slept: list[float] = []

    async def fake_sleep(seconds):
        slept.append(seconds)

    monkeypatch.setattr("tidalwave.musicbrainz.client.asyncio.sleep", fake_sleep)
    busy = respx.get(f"{BASE}/recording").respond(503, headers={"Retry-After": "1"})
    with pytest.raises(MusicBrainzBusy):
        await client.search_recordings("Nova Rail", "Glass Hour")
    assert busy.call_count == 5
    assert slept == [1, 2, 3, 4]


@respx.mock
async def test_a_long_retry_after_is_rate_limiting(client, monkeypatch):
    monkeypatch.setattr("tidalwave.musicbrainz.client.asyncio.sleep", _no_sleep)
    slow = respx.get(f"{BASE}/release-group").respond(503, headers={"Retry-After": "60"})
    with pytest.raises(MusicBrainzRateLimited):
        await client.search_release_groups("Nova Rail", "Glass Hour")
    assert slow.call_count == 1
