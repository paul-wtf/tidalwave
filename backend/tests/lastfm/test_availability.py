from tidalwave.lastfm import availability
from tidalwave.lastfm.availability import LastfmAvailability
from tidalwave.lastfm.client import LastfmError


def test_availability_recovers_after_an_hour(monkeypatch):
    now = {"t": 1000.0}
    monkeypatch.setattr(availability, "_clock", lambda: now["t"])
    state = LastfmAvailability()
    assert state.available()

    state.mark_unavailable()
    assert not state.available()
    now["t"] += 3599
    assert not state.available()
    now["t"] += 2
    assert state.available()


def test_error_33_means_unavailable():
    assert LastfmError(33, "Pro Required").unavailable
    assert not LastfmError(8, "Operation failed").unavailable
