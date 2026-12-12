from __future__ import annotations

import base64
import hashlib
import secrets
from dataclasses import dataclass
from urllib.parse import urlencode

import httpx

SCOPE = "user.read"
_JSON_API = "application/vnd.api+json"


class TidalAuthError(Exception):
    pass


@dataclass(frozen=True, slots=True)
class TidalIdentity:
    id: str
    email: str | None
    email_verified: bool
    first_name: str | None


def new_pkce() -> tuple[str, str]:
    verifier = secrets.token_urlsafe(64)
    digest = hashlib.sha256(verifier.encode()).digest()
    return verifier, base64.urlsafe_b64encode(digest).rstrip(b"=").decode()


def _json(resp: httpx.Response) -> dict:
    try:
        data = resp.json()
    except ValueError as e:
        raise TidalAuthError(f"Tidal answered {resp.status_code} without JSON") from e
    if not resp.is_success or not isinstance(data, dict):
        raise TidalAuthError(f"Tidal answered {resp.status_code}")
    return data


def _text(value: object) -> str | None:
    return value if isinstance(value, str) and value else None


class TidalAuth:
    def __init__(
        self,
        http: httpx.AsyncClient,
        *,
        client_id: str,
        client_secret: str,
        auth_url: str,
        token_url: str,
        api_url: str,
    ) -> None:
        self._http = http
        self._client_id = client_id
        self._client_secret = client_secret
        self._auth_url = auth_url
        self._token_url = token_url
        self._api = api_url.rstrip("/")

    def authorize_url(self, *, redirect_uri: str, state: str, challenge: str) -> str:
        return f"{self._auth_url}?" + urlencode({
            "response_type": "code",
            "client_id": self._client_id,
            "redirect_uri": redirect_uri,
            "scope": SCOPE,
            "code_challenge_method": "S256",
            "code_challenge": challenge,
            "state": state,
        })

    async def exchange(self, *, code: str, verifier: str, redirect_uri: str) -> str:
        resp = await self._http.post(self._token_url, data={
            "grant_type": "authorization_code",
            "client_id": self._client_id,
            "client_secret": self._client_secret,
            "code": code,
            "redirect_uri": redirect_uri,
            "code_verifier": verifier,
        })
        token = _text(_json(resp).get("access_token"))
        if token is None:
            raise TidalAuthError("Tidal issued no access token")
        return token

    async def identity(self, token: str) -> TidalIdentity:
        resp = await self._http.get(
            f"{self._api}/users/me",
            headers={"Authorization": f"Bearer {token}", "Accept": _JSON_API},
        )
        data = _json(resp).get("data")
        if not isinstance(data, dict) or (user_id := _text(data.get("id"))) is None:
            raise TidalAuthError("Tidal sent no user id")
        raw = data.get("attributes")
        attributes: dict = raw if isinstance(raw, dict) else {}
        return TidalIdentity(
            id=user_id,
            email=_text(attributes.get("email")),
            email_verified=attributes.get("emailVerified") is True,
            first_name=_text(attributes.get("firstName")),
        )
