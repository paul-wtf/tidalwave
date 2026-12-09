"""Listens a scrobbler sends in ListenBrainz's submit-listens format."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any, Literal, cast

from sqlalchemy import func, update
from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import Listen, ScrobbleToken, TrackDuration
from tidalwave.scrobble.dedup import PlayKey, covered
from tidalwave.spellings.service import album_alias_map, alias_map, track_alias_map

MAX_IMPORT = 1000
MAX_LENGTH_SEC = 3 * 60 * 60
# The lower bound ListenBrainz enforces (and Pano Scrobbler quotes), so a listen
# one accepts the other does too.
EARLIEST_LISTEN = 1033410600
# A phone whose clock runs ahead still gets its listens in.
CLOCK_SKEW_SEC = 24 * 60 * 60

ListenType = Literal["single", "import", "playing_now"]


class SubmissionError(ValueError):
    pass


@dataclass(frozen=True, slots=True)
class SubmittedListen:
    artist: str
    track: str
    album: str | None
    listened_at: datetime | None
    duration_sec: int | None
    track_mbid: str | None
    album_mbid: str | None
    artist_mbid: str | None


@dataclass(frozen=True, slots=True)
class Submission:
    listen_type: ListenType
    listens: tuple[SubmittedListen, ...]


def _text(value: object) -> str | None:
    return value.strip() or None if isinstance(value, str) else None


def _number(value: object) -> float | None:
    if isinstance(value, bool) or not isinstance(value, int | float):
        return None
    return float(value)


def _length(info: dict[str, Any]) -> int | None:
    ms = _number(info.get("duration_ms"))
    seconds = int(ms // 1000) if ms is not None else None
    if seconds is None:
        raw = _number(info.get("duration"))
        seconds = int(raw) if raw is not None else None
    return seconds if seconds is not None and 1 <= seconds <= MAX_LENGTH_SEC else None


def _listen(item: object, listen_type: ListenType) -> SubmittedListen:
    item = item if isinstance(item, dict) else {}
    meta = item.get("track_metadata")
    meta = meta if isinstance(meta, dict) else {}
    artist, track = _text(meta.get("artist_name")), _text(meta.get("track_name"))
    if artist is None or track is None:
        raise SubmissionError(
            "track_metadata.artist_name and track_metadata.track_name are required."
        )
    stamp = item.get("listened_at")
    if listen_type == "playing_now":
        if stamp is not None:
            raise SubmissionError("playing_now must not carry listened_at.")
        listened_at = None
    else:
        if stamp is None:
            raise SubmissionError("listened_at is required for single and import.")
        if isinstance(stamp, bool) or not isinstance(stamp, int):
            raise SubmissionError("listened_at must be an integer timestamp.")
        if not EARLIEST_LISTEN <= stamp <= datetime.now(UTC).timestamp() + CLOCK_SKEW_SEC:
            raise SubmissionError("listened_at must lie between 2002-10-01 and now.")
        listened_at = datetime.fromtimestamp(stamp, tz=UTC)
    info = meta.get("additional_info")
    info = info if isinstance(info, dict) else {}
    artist_mbids = info.get("artist_mbids")
    return SubmittedListen(
        artist=artist,
        track=track,
        album=_text(meta.get("release_name")),
        listened_at=listened_at,
        duration_sec=_length(info),
        track_mbid=_text(info.get("track_mbid")),
        album_mbid=_text(info.get("release_mbid")),
        artist_mbid=_text(artist_mbids[0]) if isinstance(artist_mbids, list) and artist_mbids
        else None,
    )


def parse_submission(body: object) -> Submission:
    if not isinstance(body, dict):
        raise SubmissionError("Invalid JSON document submitted.")
    listen_type = body.get("listen_type")
    if listen_type not in ("single", "playing_now", "import"):
        raise SubmissionError("listen_type must be one of single, playing_now, import.")
    kind = cast(ListenType, listen_type)
    payload = body.get("payload")
    if not isinstance(payload, list) or not payload:
        raise SubmissionError("payload must be a non-empty list.")
    if kind != "import" and len(payload) != 1:
        raise SubmissionError("single and playing_now take exactly one listen.")
    if len(payload) > MAX_IMPORT:
        raise SubmissionError("import takes at most 1000 listens.")
    return Submission(kind, tuple(_listen(item, kind) for item in payload))


async def store_listens(
    session: AsyncSession, user_id: int, token_id: int, listens: Sequence[SubmittedListen]
) -> int:
    """Store dated listens under the user's merged spellings, leaving out those
    another scrobbler already reported. Returns how many were stored."""
    aliases = await alias_map(session, user_id)
    album_aliases = await album_alias_map(session, user_id)
    track_aliases = await track_alias_map(session, user_id)
    dated = [listen for listen in listens if listen.listened_at is not None]
    named = []
    for listen in dated:
        artist = aliases.get(listen.artist, listen.artist)
        album = (
            album_aliases.get((artist, listen.album), listen.album)
            if listen.album is not None else None
        )
        named.append((listen, artist, album, track_aliases.get((artist, listen.track), listen.track)))
    known = await covered(
        session,
        user_id,
        [PlayKey(listen.artist, artist, listen.track, cast(datetime, listen.listened_at))
         for listen, artist, _, _ in named],
        skip_token_id=token_id,
    )
    rows = [
        {
            "user_id": user_id,
            "track_title": track,
            "track_title_raw": listen.track,
            "artist": artist,
            "artist_raw": listen.artist,
            "album": album,
            "album_raw": listen.album,
            "played_at": listen.listened_at,
            "track_mbid": listen.track_mbid,
            "artist_mbid": listen.artist_mbid,
            "album_mbid": listen.album_mbid,
            "duration_sec": listen.duration_sec,
            "source": "scrobble",
            "scrobble_token_id": token_id,
        }
        for i, (listen, artist, album, track) in enumerate(named)
        if i not in known
    ]
    inserted = 0
    if rows:
        result = await session.execute(
            pg_insert(Listen).values(rows)
            .on_conflict_do_nothing(constraint="uq_listen_dedup")
            .returning(Listen.id)
        )
        inserted = len(result.fetchall())
    for listen, artist, _, track in named:
        if listen.duration_sec is not None:
            await _remember_length(session, artist, track, listen.duration_sec)
    await session.execute(
        update(ScrobbleToken).where(ScrobbleToken.id == token_id).values(last_used_at=func.now())
    )
    return inserted


async def _remember_length(session: AsyncSession, artist: str, track: str, length: int) -> None:
    stmt = pg_insert(TrackDuration).values(artist=artist, track_title=track, duration_sec=length)
    await session.execute(
        stmt.on_conflict_do_update(
            constraint="uq_track_duration",
            set_={"duration_sec": func.coalesce(TrackDuration.duration_sec, length)},
        )
    )
