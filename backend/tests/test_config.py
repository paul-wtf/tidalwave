import pytest

from tidalwave.config import Settings, valid_email


def test_defaults():
    s = Settings()
    assert s.database_url.startswith("postgresql+asyncpg://")
    assert s.registration_mode == "allowlist"
    assert s.registration_allowlist == []


def test_allowlist_parses_csv(monkeypatch):
    monkeypatch.setenv("TIDALWAVE_REGISTRATION_ALLOWLIST", "alice@a.test, bob@b.test")
    s = Settings()
    assert s.registration_allowlist == ["alice@a.test", "bob@b.test"]
    assert s.ignored_allowlist == []


def test_allowlist_ignores_entries_that_are_not_email_addresses(monkeypatch, caplog):
    monkeypatch.setenv("TIDALWAVE_REGISTRATION_ALLOWLIST", "a@b.test,lastfmname, x@")
    s = Settings()
    assert s.registration_allowlist == ["a@b.test"]
    assert s.ignored_allowlist == ["lastfmname", "x@"]
    warnings = [r.getMessage() for r in caplog.records if r.levelname == "WARNING"]
    assert warnings == [
        "ignoring allowlist entry 'lastfmname': not an email address",
        "ignoring allowlist entry 'x@': not an email address",
    ]


@pytest.mark.parametrize(("value", "valid"), [
    ("a@b.test", True), ("first.last+tag@sub.example.org", True),
    ("a@b", False), ("@b.test", False), ("a b@c.test", False), ("name", False),
])
def test_valid_email(value, valid):
    assert valid_email(value) is valid


def test_tidal_app_settings(monkeypatch):
    s = Settings()
    assert (s.tidal_client_id, s.tidal_client_secret) == ("", "")
    assert s.tidal_auth_url == "https://login.tidal.com/authorize"
    assert s.tidal_token_url == "https://auth.tidal.com/v1/oauth2/token"
    assert s.tidal_api_url == "https://openapi.tidal.com/v2"
    monkeypatch.setenv("TIDALWAVE_TIDAL_CLIENT_ID", "cid")
    monkeypatch.setenv("TIDALWAVE_TIDAL_CLIENT_SECRET", "secret")
    s = Settings()
    assert (s.tidal_client_id, s.tidal_client_secret) == ("cid", "secret")


def test_invalid_registration_mode_rejected(monkeypatch):
    monkeypatch.setenv("TIDALWAVE_REGISTRATION_MODE", "nonsense")
    with pytest.raises(ValueError):
        Settings()


def test_musicbrainz_defaults_and_overrides(monkeypatch):
    s = Settings()
    assert s.musicbrainz_url == "https://musicbrainz.org/ws/2"
    assert s.musicbrainz_budget == 20
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_URL", "http://mirror.test/ws/2")
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_BUDGET", "0")
    s = Settings()
    assert (s.musicbrainz_url, s.musicbrainz_budget) == ("http://mirror.test/ws/2", 0)
    monkeypatch.setenv("TIDALWAVE_MUSICBRAINZ_BUDGET", "-1")
    with pytest.raises(ValueError):
        Settings()


def test_deezer_defaults_and_overrides(monkeypatch):
    s = Settings()
    assert (s.deezer_url, s.deezer_budget) == ("https://api.deezer.com", 50)
    monkeypatch.setenv("TIDALWAVE_DEEZER_URL", "http://deezer.test")
    monkeypatch.setenv("TIDALWAVE_DEEZER_BUDGET", "0")
    assert (Settings().deezer_url, Settings().deezer_budget) == ("http://deezer.test", 0)
    monkeypatch.setenv("TIDALWAVE_DEEZER_BUDGET", "-1")
    with pytest.raises(ValueError):
        Settings()


def test_linkhop_url_is_empty_by_default_and_must_be_a_web_address(monkeypatch):
    assert Settings().linkhop_url == ""
    monkeypatch.setenv("TIDALWAVE_LINKHOP_URL", "https://linkhop.example/app/")
    assert Settings().linkhop_url == "https://linkhop.example/app"
    monkeypatch.setenv("TIDALWAVE_LINKHOP_URL", "javascript:alert(1)")
    with pytest.raises(ValueError):
        Settings()
