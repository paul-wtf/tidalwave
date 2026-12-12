from __future__ import annotations

from dataclasses import dataclass

import httpx

from tidalwave.lastfm.signing import sign

_API = "https://ws.audioscrobbler.com/2.0/"


@dataclass(frozen=True, slots=True)
class LastfmError(Exception):
    code: int
    message: str

    def __str__(self) -> str:
        return f"Last.fm error {self.code}: {self.message}"


def _raise_for_status(resp: httpx.Response) -> None:
    # httpx's own message quotes the request URL, which holds the keys.
    if resp.is_error:
        raise httpx.HTTPStatusError(
            f"Last.fm answered {resp.status_code}", request=resp.request, response=resp
        ) from None


class LastfmClient:
    def __init__(self, http: httpx.AsyncClient, *, api_key: str, api_secret: str) -> None:
        self._http = http
        self._key = api_key
        self._secret = api_secret

    async def _call(self, params: dict[str, str], *, signed: bool) -> dict:
        q = {**params, "api_key": self._key, "format": "json"}
        if signed:
            q["api_sig"] = sign({**params, "api_key": self._key}, secret=self._secret)
        resp = await self._http.get(_API, params=q)
        try:
            data = resp.json()
        except ValueError:
            _raise_for_status(resp)
            raise
        if "error" in data:
            raise LastfmError(int(data["error"]), data.get("message", ""))
        _raise_for_status(resp)
        return data

    async def get_session(self, token: str) -> tuple[str, str]:
        """Exchange an auth token for (username, session_key)."""
        data = await self._call(
            {"method": "auth.getSession", "token": token}, signed=True
        )
        session = data["session"]
        return session["name"], session["key"]
