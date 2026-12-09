from __future__ import annotations

import time


def _clock() -> float:
    return time.monotonic()


class LastfmAvailability:
    """Whether this process should still ask Last.fm for reads. Once Last.fm
    refuses this API key (error 33), asking again before an hour has passed
    only costs a request per page view."""

    SKIP_SECONDS = 3600.0

    def __init__(self) -> None:
        self._until: float | None = None

    def available(self) -> bool:
        return self._until is None or _clock() >= self._until

    def mark_unavailable(self) -> None:
        self._until = _clock() + self.SKIP_SECONDS
