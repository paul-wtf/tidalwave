from __future__ import annotations

from sqlalchemy import and_, func, select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import AlbumArt, AlbumYear, ArtistTags, Listen, TrackDuration
from tidalwave.stats.queries import (
    _entity,
    _scope,
    artist_cover_subquery,
    bounded,
    listening_clock,
    listening_weekday,
)
from tidalwave.stats.scope import Scope, iso_in


def _iso(value, tz: str) -> str | None:
    return iso_in(value, tz) if value is not None else None


async def _totals(session, scope, artist, album, track) -> tuple[int, int, int]:
    """Listens, seconds listened and listens without a known length."""
    stmt = _entity(
        _scope(select(
            func.count(),
            func.coalesce(func.sum(Listen.duration_sec), 0),
            func.count().filter(Listen.duration_sec.is_(None)),
        ), scope),
        artist, album, track,
    )
    row = (await session.execute(stmt)).one()
    return int(row[0]), int(row[1]), int(row[2])


async def _span(session, scope, artist, album, track) -> tuple[str | None, str | None]:
    stmt = _entity(
        bounded(select(func.min(Listen.played_at), func.max(Listen.played_at)), scope),
        artist, album, track,
    )
    first, last = (await session.execute(stmt)).one()
    return _iso(first, scope.tz), _iso(last, scope.tz)


async def _album_art_row(
    session: AsyncSession, artist: str, album: str | None
) -> tuple[str | None, int | None]:
    if album is None:
        return None, None
    row = (
        await session.execute(
            select(AlbumArt.image_url, AlbumArt.track_count).where(
                AlbumArt.artist == artist, AlbumArt.album == album
            )
        )
    ).first()
    if row is None:
        return None, None
    return row[0], row[1]


async def _cover(session, artist: str, album: str | None) -> str | None:
    image_url, _ = await _album_art_row(session, artist, album)
    return image_url


async def artist_detail(session: AsyncSession, scope: Scope, artist: str) -> dict | None:
    first, last = await _span(session, scope, artist, None, None)
    if first is None:
        return None
    listens, seconds, unknown = await _totals(session, scope, artist, None, None)
    rank = None
    if listens:
        counts = _scope(
            select(Listen.artist.label("artist"), func.count().label("n")), scope
        ).group_by(Listen.artist).subquery()
        ahead = (
            select(func.count())
            .select_from(counts)
            .where((counts.c.n > listens) | and_(counts.c.n == listens, counts.c.artist < artist))
        )
        rank = int((await session.execute(ahead)).scalar_one()) + 1
    cover = artist_cover_subquery(scope, artist)
    image_url = (await session.execute(select(cover.c.image_url))).scalar_one_or_none()
    tags_row = (
        await session.execute(select(ArtistTags.tags).where(ArtistTags.artist == artist))
    ).scalar_one_or_none()
    tags = list(tags_row[:5]) if tags_row else []
    hours = await listening_clock(session, scope, artist=artist)
    weekdays = await listening_weekday(session, scope, artist=artist)
    return {
        "artist": artist, "listens": listens, "seconds": seconds,
        "unknown_duration_listens": unknown, "rank": rank,
        "first_listen": first, "last_listen": last, "image_url": image_url,
        "tags": tags, "hours": hours, "weekdays": weekdays,
    }


async def album_detail(session: AsyncSession, scope: Scope, artist: str, album: str) -> dict | None:
    first, last = await _span(session, scope, artist, album, None)
    if first is None:
        return None
    listens, seconds, unknown = await _totals(session, scope, artist, album, None)
    image_url, track_count = await _album_art_row(session, artist, album)
    year = (
        await session.execute(
            select(AlbumYear.year).where(AlbumYear.artist == artist, AlbumYear.album == album)
        )
    ).scalar_one_or_none()
    hours = await listening_clock(session, scope, artist=artist, album=album)
    weekdays = await listening_weekday(session, scope, artist=artist, album=album)
    return {
        "artist": artist, "album": album, "listens": listens, "seconds": seconds,
        "unknown_duration_listens": unknown, "first_listen": first, "last_listen": last,
        "image_url": image_url, "year": year, "track_count": track_count,
        "hours": hours, "weekdays": weekdays,
    }


async def _track_albums(session: AsyncSession, scope: Scope, artist: str, track: str) -> list[dict]:
    def query_albums(base_stmt):
        return (
            _entity(base_stmt, artist, None, track)
            .outerjoin(
                AlbumArt,
                and_(AlbumArt.artist == Listen.artist, AlbumArt.album == Listen.album),
            )
            .where(Listen.album.is_not(None))
            .group_by(Listen.album, AlbumArt.image_url)
            .order_by(func.count().desc(), Listen.album.asc())
        )

    rows = (
        await session.execute(
            query_albums(_scope(select(Listen.album, func.count(), AlbumArt.image_url), scope))
        )
    ).all()
    if not rows:
        rows = (
            await session.execute(
                query_albums(bounded(select(Listen.album, func.count(), AlbumArt.image_url), scope))
            )
        ).all()
    return [
        {"album": r[0], "listens": int(r[1]), "image_url": r[2]}
        for r in rows
        if r[0] is not None
    ]


async def track_detail(session: AsyncSession, scope: Scope, artist: str, track: str) -> dict | None:
    first, last = await _span(session, scope, artist, None, track)
    if first is None:
        return None
    listens, seconds, unknown = await _totals(session, scope, artist, None, track)
    albums = await _track_albums(session, scope, artist, track)
    album = albums[0]["album"] if albums else None
    image_url = albums[0]["image_url"] if albums else await _cover(session, artist, album)

    duration_sec = (
        await session.execute(
            select(TrackDuration.duration_sec).where(
                TrackDuration.artist == artist, TrackDuration.track_title == track
            )
        )
    ).scalar_one_or_none()
    if duration_sec is None:
        duration_sec = (
            await session.execute(
                _entity(bounded(select(func.max(Listen.duration_sec)), scope), artist, None, track)
            )
        ).scalar_one_or_none()

    loved = bool(
        (
            await session.execute(
                _entity(
                    bounded(select(func.bool_or(Listen.loved)), scope),
                    artist, None, track,
                )
            )
        ).scalar_one_or_none()
    )
    hours = await listening_clock(session, scope, artist=artist, track=track)
    weekdays = await listening_weekday(session, scope, artist=artist, track=track)
    return {
        "artist": artist, "track": track, "album": album, "listens": listens, "seconds": seconds,
        "unknown_duration_listens": unknown, "first_listen": first, "last_listen": last, "image_url": image_url,
        "duration_sec": duration_sec, "loved": loved, "albums": albums,
        "hours": hours, "weekdays": weekdays,
    }
