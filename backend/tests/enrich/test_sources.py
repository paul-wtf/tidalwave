import httpx
import pytest
import respx

from tidalwave.deezer.client import AlbumHit, DeezerRateLimited
from tidalwave.enrich.matching import TrackCandidate, wanted_for
from tidalwave.enrich.sources import (
    CAA,
    DeezerCovers,
    DeezerLengths,
    LastfmCovers,
    LastfmGenres,
    LastfmLengths,
    LookupUnavailable,
    MusicBrainzCovers,
    MusicBrainzGenres,
    MusicBrainzLengths,
    ask_each,
)
from tidalwave.lastfm.client import LastfmError
from tidalwave.models.domain import AlbumInfo
from tidalwave.musicbrainz.client import MusicBrainzBusy, MusicBrainzRateLimited, ReleaseGroupHit

W = wanted_for("Nova Rail", "Nova Rail", "Glass Hour", "Glass Hour")


class FakeLastfm:
    def __init__(self, result=None, error=None):
        self.result, self.error, self.calls = result, error, []

    async def get_track_info(self, artist, track):
        self.calls.append((artist, track))
        if self.error:
            raise self.error
        return self.result


class FakeSearch:
    def __init__(self, candidates=None, error=None):
        self.candidates, self.error, self.calls = candidates or [], error, []

    async def search_recordings(self, artist, title):
        return await self._answer(artist, title)

    async def search_tracks(self, artist, title):
        return await self._answer(artist, title)

    async def _answer(self, artist, title):
        self.calls.append((artist, title))
        if self.error:
            raise self.error
        return self.candidates


def _cand(**kw):
    values = {"title": "Glass Hour", "artists": ("Nova Rail",), "albums": ("Glass Hour",),
              "length_sec": 201, "score": 100, "full_credits": True}
    values.update(kw)
    return TrackCandidate(**values)


async def test_lastfm_adapter_asks_with_the_stored_artist():
    client = FakeLastfm(215)
    assert await LastfmLengths(client).track_length(W) == 215
    assert client.calls == [("Nova Rail", "Glass Hour")]


@pytest.mark.parametrize("code", [29, 33])
async def test_lastfm_adapter_turns_rate_limit_and_pro_required_into_unavailable(code):
    with pytest.raises(LookupUnavailable):
        await LastfmLengths(FakeLastfm(error=LastfmError(code, "x"))).track_length(W)


async def test_lastfm_adapter_not_found_is_none():
    assert await LastfmLengths(FakeLastfm(error=LastfmError(6, "x"))).track_length(W) is None


async def test_lastfm_adapter_reraises_other_errors():
    with pytest.raises(LastfmError):
        await LastfmLengths(FakeLastfm(error=LastfmError(8, "x"))).track_length(W)


async def test_musicbrainz_adapter_uses_pick_length():
    client = FakeSearch([_cand(artists=("Somebody Else",), length_sec=999), _cand(length_sec=201)])
    assert await MusicBrainzLengths(client).track_length(W) == 201
    assert client.calls == [("Nova Rail", "Glass Hour")]


async def test_musicbrainz_adapter_rate_limit_is_unavailable():
    with pytest.raises(LookupUnavailable):
        await MusicBrainzLengths(FakeSearch(error=MusicBrainzRateLimited())).track_length(W)


class BusyFor(FakeSearch):
    def __init__(self, busy_titles):
        super().__init__([_cand()])
        self.busy_titles = busy_titles

    async def search_recordings(self, artist, title):
        if title in self.busy_titles:
            raise MusicBrainzBusy
        return [_cand(title=title)]


async def test_a_busy_musicbrainz_skips_the_item_and_goes_on():
    items = [wanted_for("Nova Rail", "Nova Rail", t, None) for t in ("One", "Two", "Three")]
    recorded: list[tuple[str, int | None]] = []

    async def record(item, length):
        recorded.append((item.title, length))

    lengths = MusicBrainzLengths(BusyFor({"Two"}))
    await ask_each("musicbrainz", items, lengths.track_length, record)

    assert recorded == [("One", 201), ("Three", 201)]


async def test_musicbrainz_busy_three_times_in_a_row_ends_the_run():
    items = [wanted_for("Nova Rail", "Nova Rail", t, None) for t in ("A", "B", "C", "D")]
    recorded: list[str] = []

    async def record(item, length):
        recorded.append(item.title)

    await ask_each(
        "musicbrainz", items, MusicBrainzLengths(BusyFor({"A", "B", "C"})).track_length, record
    )

    assert recorded == []


class FakeAlbums:
    def __init__(self, groups=None, albums=None, error=None):
        self.groups, self.albums, self.error = groups or [], albums or [], error

    async def search_release_groups(self, artist, album):
        if self.error:
            raise self.error
        return self.groups

    async def search_albums(self, artist, album):
        if self.error:
            raise self.error
        return self.albums


@respx.mock
async def test_musicbrainz_covers_take_the_caa_front_of_the_matching_group():
    respx.head(f"{CAA}/release-group/rg-good/front-250").respond(307, headers={
        "Location": "https://archive.test/front.jpg"})
    respx.head("https://archive.test/front.jpg").respond(200)
    groups = [
        ReleaseGroupHit(id="rg-bad", title="One", artists=("Somebody Else",), release_id="r0"),
        ReleaseGroupHit(id="rg-good", title="One (Deluxe)", artists=("B",), release_id="r1"),
    ]
    async with httpx.AsyncClient() as http:
        found = await MusicBrainzCovers(FakeAlbums(groups), http).album_cover("A", "A, B", "One")
    assert found == AlbumInfo(image_url=f"{CAA}/release-group/rg-good/front-250", mbid="r1")


@respx.mock
async def test_musicbrainz_covers_without_caa_image_still_give_the_release():
    respx.head(f"{CAA}/release-group/rg/front-250").respond(404)
    groups = [ReleaseGroupHit(id="rg", title="One", artists=("A",), release_id="r1")]
    async with httpx.AsyncClient() as http:
        found = await MusicBrainzCovers(FakeAlbums(groups), http).album_cover("A", None, "One")
    assert found == AlbumInfo(image_url=None, mbid="r1")


async def test_musicbrainz_covers_none_without_match_and_rate_limit_unavailable():
    async with httpx.AsyncClient() as http:
        assert await MusicBrainzCovers(FakeAlbums([]), http).album_cover("A", None, "One") is None
        with pytest.raises(LookupUnavailable):
            await MusicBrainzCovers(
                FakeAlbums(error=MusicBrainzRateLimited()), http
            ).album_cover("A", None, "One")


async def test_deezer_covers_take_the_first_matching_album():
    albums = [AlbumHit(title="One", artist="Somebody Else", cover_url="https://dz/x.jpg"),
              AlbumHit(title="One", artist="A", cover_url="https://dz/one.jpg")]
    assert await DeezerCovers(FakeAlbums(albums=albums)).album_cover("A", None, "One") == AlbumInfo(
        image_url="https://dz/one.jpg")
    assert await DeezerCovers(FakeAlbums(albums=albums[:1])).album_cover("A", None, "One") is None


async def test_lastfm_covers_map_unavailable():
    class Client:
        async def get_album_info(self, artist, album):
            raise LastfmError(33, "Pro Required")

    with pytest.raises(LookupUnavailable):
        await LastfmCovers(Client()).album_cover("A", None, "One")


async def test_lastfm_adapters_pause_between_requests(monkeypatch):
    slept: list[float] = []

    async def fake_sleep(seconds):
        slept.append(seconds)

    monkeypatch.setattr("tidalwave.enrich.sources.asyncio.sleep", fake_sleep)

    class Client:
        async def get_track_info(self, artist, track):
            raise LastfmError(6, "not found")

        async def get_album_info(self, artist, album):
            return AlbumInfo()

        async def get_artist_top_tags(self, artist):
            return []

    await LastfmLengths(Client()).track_length(W)
    await LastfmCovers(Client()).album_cover("A", None, "One")
    await LastfmGenres(Client()).artist_genres("A")
    assert slept == [0.1, 0.1, 0.1]


async def test_lastfm_genres_go_through_pick_genres():
    class Client:
        async def get_artist_top_tags(self, artist):
            return [("Electronic", 100), ("seen live", 80), ("House", 50)]

    assert await LastfmGenres(Client()).artist_genres("Daft Punk") == ["electronic", "house"]


async def test_musicbrainz_genres_use_the_first_of_joined_artists():
    class Client:
        def __init__(self):
            self.calls = []

        async def artist_genres(self, name):
            self.calls.append(name)
            return {"Nova Rail": [("Hardstyle", 100), ("edm", 10)]}.get(name)

    client = Client()
    assert await MusicBrainzGenres(client).artist_genres("Nova Rail, Kite Sun") == ["hardstyle"]
    assert client.calls == ["Nova Rail, Kite Sun", "Nova Rail"]
    client.calls.clear()
    assert await MusicBrainzGenres(client).artist_genres("Unknown") is None
    assert client.calls == ["Unknown"]


async def test_musicbrainz_genres_prefer_an_artist_whose_name_has_a_comma():
    class Client:
        async def artist_genres(self, name):
            return {"Earth, Wind & Fire": [("funk", 100)], "Earth": [("drone", 100)]}.get(name)

    assert await MusicBrainzGenres(Client()).artist_genres("Earth, Wind & Fire") == ["funk"]


async def test_deezer_adapter_uses_pick_length_and_rate_limit():
    client = FakeSearch([_cand(full_credits=False, length_sec=205)])
    assert await DeezerLengths(client).track_length(W) == 205
    with pytest.raises(LookupUnavailable):
        await DeezerLengths(FakeSearch(error=DeezerRateLimited())).track_length(W)
