import pytest

from tidalwave.deezer.client import DeezerRateLimited
from tidalwave.enrich.matching import TrackCandidate, wanted_for
from tidalwave.enrich.sources import (
    DeezerLengths,
    LastfmLengths,
    LookupUnavailable,
    MusicBrainzLengths,
)
from tidalwave.lastfm.client import LastfmError
from tidalwave.musicbrainz.client import MusicBrainzRateLimited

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


async def test_deezer_adapter_uses_pick_length_and_rate_limit():
    client = FakeSearch([_cand(full_credits=False, length_sec=205)])
    assert await DeezerLengths(client).track_length(W) == 205
    with pytest.raises(LookupUnavailable):
        await DeezerLengths(FakeSearch(error=DeezerRateLimited())).track_length(W)
