import base64
import hashlib
from urllib.parse import parse_qsl, urlsplit

import httpx
import pytest
import respx

from tidalwave.tidal.client import TidalAuth, TidalAuthError, TidalIdentity, new_pkce

AUTH = "https://login.tidal.test/authorize"
TOKEN = "https://auth.tidal.test/v1/oauth2/token"
API = "https://openapi.tidal.test/v2"
REDIRECT = "https://tw.test/auth/tidal/callback"


@pytest.fixture
async def tidal():
    async with httpx.AsyncClient() as http:
        yield TidalAuth(
            http, client_id="cid", client_secret="secret",
            auth_url=AUTH, token_url=TOKEN, api_url=API + "/",
        )


def test_new_pkce_challenge_is_the_s256_of_the_verifier():
    verifier, challenge = new_pkce()
    digest = hashlib.sha256(verifier.encode()).digest()
    assert challenge == base64.urlsafe_b64encode(digest).rstrip(b"=").decode()
    assert 43 <= len(verifier) <= 128
    assert "=" not in verifier + challenge
    assert new_pkce()[0] != verifier


def test_authorize_url_carries_pkce_state_and_scope(tidal):
    url = tidal.authorize_url(redirect_uri=REDIRECT, state="st", challenge="ch")
    parts = urlsplit(url)
    assert f"{parts.scheme}://{parts.netloc}{parts.path}" == AUTH
    assert dict(parse_qsl(parts.query)) == {
        "response_type": "code", "client_id": "cid", "redirect_uri": REDIRECT,
        "scope": "user.read", "code_challenge_method": "S256", "code_challenge": "ch",
        "state": "st",
    }


@respx.mock
async def test_exchange_posts_the_code_with_verifier_and_secret(tidal):
    route = respx.post(TOKEN).respond(json={"access_token": "tok", "expires_in": 14400})

    assert await tidal.exchange(code="c0de", verifier="v", redirect_uri=REDIRECT) == "tok"
    assert dict(parse_qsl(route.calls.last.request.content.decode())) == {
        "grant_type": "authorization_code", "client_id": "cid", "client_secret": "secret",
        "code": "c0de", "redirect_uri": REDIRECT, "code_verifier": "v",
    }


@respx.mock
@pytest.mark.parametrize("response", [
    httpx.Response(400, json={"error": "invalid_grant"}),
    httpx.Response(200, json={"token_type": "Bearer"}),
    httpx.Response(200, text="not json"),
])
async def test_exchange_failure_raises(tidal, response):
    respx.post(TOKEN).mock(return_value=response)
    with pytest.raises(TidalAuthError):
        await tidal.exchange(code="c0de", verifier="v", redirect_uri=REDIRECT)


@respx.mock
async def test_identity_reads_users_me(tidal):
    route = respx.get(f"{API}/users/me").respond(json={"data": {
        "id": "42", "type": "users",
        "attributes": {"email": "a@b.test", "emailVerified": True, "firstName": "Ada"},
    }})

    assert await tidal.identity("tok") == TidalIdentity("42", "a@b.test", True, "Ada")
    request = route.calls.last.request
    assert request.headers["authorization"] == "Bearer tok"
    assert request.headers["accept"] == "application/vnd.api+json"


@respx.mock
async def test_identity_without_optional_attributes(tidal):
    respx.get(f"{API}/users/me").respond(json={"data": {"id": "42", "attributes": {}}})
    assert await tidal.identity("tok") == TidalIdentity("42", None, False, None)


@respx.mock
@pytest.mark.parametrize("response", [
    httpx.Response(401, json={"errors": []}),
    httpx.Response(200, json={"data": {"attributes": {}}}),
    httpx.Response(200, text="not json"),
])
async def test_identity_failure_raises(tidal, response):
    respx.get(f"{API}/users/me").mock(return_value=response)
    with pytest.raises(TidalAuthError):
        await tidal.identity("tok")
