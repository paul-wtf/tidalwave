import pytest

from tidalwave.auth.registration import RegistrationDenied, ensure_allowed


def test_open_mode_allows_anyone():
    ensure_allowed(None, False, mode="open", allowlist=[])


def test_allowlist_allows_a_listed_verified_email_ignoring_case():
    ensure_allowed("Alice@Example.test", True, mode="allowlist", allowlist=["alice@example.TEST"])


@pytest.mark.parametrize(("email", "verified"), [
    ("mallory@example.test", True),
    ("alice@example.test", False),
    (None, True),
])
def test_allowlist_denies(email, verified):
    with pytest.raises(RegistrationDenied):
        ensure_allowed(email, verified, mode="allowlist", allowlist=["alice@example.test"])
