from __future__ import annotations

from typing import Literal

from itsdangerous import BadSignature, URLSafeTimedSerializer

FLOW_COOKIE = "tw_tidal_flow"
PENDING_COOKIE = "tw_pending"
FLOW_MAX_AGE = 600
PENDING_MAX_AGE = 1800

Intent = Literal["signin", "attach"]


class FlowCodec:
    """Signed, time-limited cookies for a Tidal sign-in in progress: the PKCE
    verifier and state until the callback, then the Tidal account waiting for
    a name."""

    def __init__(self, secret: str) -> None:
        self._flow = URLSafeTimedSerializer(secret, salt="tidalwave-flow")
        self._pending = URLSafeTimedSerializer(secret, salt="tidalwave-pending")

    def encode_flow(self, state: str, verifier: str, intent: Intent) -> str:
        return self._flow.dumps({"state": state, "verifier": verifier, "intent": intent})

    def decode_flow(self, token: str | None) -> dict | None:
        return _loads(self._flow, token, FLOW_MAX_AGE)

    def encode_pending(self, tidal_user_id: str, first_name: str | None) -> str:
        return self._pending.dumps({"tidal_user_id": tidal_user_id, "first_name": first_name})

    def decode_pending(self, token: str | None) -> dict | None:
        return _loads(self._pending, token, PENDING_MAX_AGE)


def _loads(serializer: URLSafeTimedSerializer, token: str | None, max_age: int) -> dict | None:
    if not token:
        return None
    try:
        data = serializer.loads(token, max_age=max_age)
    except BadSignature:
        return None
    return data if isinstance(data, dict) else None
