from __future__ import annotations

from collections import defaultdict
from datetime import timedelta
from typing import Literal

from sqlalchemy import Integer, and_, cast, func, or_, select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import AlbumYear, ArtistTags, Listen
from tidalwave.stats.insights import SESSION_GAP
from tidalwave.stats.queries import _scope, bounded
from tidalwave.stats.scope import Scope, iso_in

_TOP_GENRES = 6
_MIN_REPEAT_STREAK = 3
_REPEAT_LIMIT = 10
_OPENER_LIMIT = 5
_DISCOVERY_MONTHS = 24


async def taste_evolution(
    session: AsyncSession,
    scope: Scope,
    *,
    bucket: Literal["month", "year"] = "month",
) -> dict:
    local = func.timezone(scope.tz, Listen.played_at)
    period = func.date_trunc(bucket, local)

    primary_genre = ArtistTags.tags[1]
    genre_rows = (
        await session.execute(
            _scope(select(period.label("p"), primary_genre.label("g"), func.count()), scope)
            .join(ArtistTags, ArtistTags.artist == Listen.artist)
            .where(func.cardinality(ArtistTags.tags) > 0)
            .group_by(period, primary_genre)
            .order_by(period.asc())
        )
    ).all()

    genre_totals: dict[str, int] = defaultdict(int)
    genre_by_period: dict[str, dict[str, int]] = defaultdict(lambda: defaultdict(int))
    for p, g, n in genre_rows:
        if not g:
            continue
        p_iso = p.date().isoformat()
        genre_totals[g] += int(n)
        genre_by_period[p_iso][g] += int(n)

    top_genres = [
        g for g, _ in sorted(genre_totals.items(), key=lambda kv: (-kv[1], kv[0]))[:_TOP_GENRES]
    ]
    top_set = set(top_genres)
    genre_periods = sorted(genre_by_period)
    has_other = any(g not in top_set for g in genre_totals)
    genre_names = [*top_genres, "other"] if has_other else top_genres
    genre_series = []
    for name in genre_names:
        if name == "other":
            vals = [
                sum(v for k, v in genre_by_period[p].items() if k not in top_set)
                for p in genre_periods
            ]
        else:
            vals = [genre_by_period[p].get(name, 0) for p in genre_periods]
        genre_series.append({"name": name, "values": vals})

    decade_expr = (AlbumYear.year // 10) * 10
    decade_rows = (
        await session.execute(
            _scope(select(period.label("p"), decade_expr.label("d"), func.count()), scope)
            .join(
                AlbumYear,
                and_(AlbumYear.artist == Listen.artist, AlbumYear.album == Listen.album),
            )
            .where(Listen.album.is_not(None), AlbumYear.year.is_not(None))
            .group_by(period, decade_expr)
            .order_by(period.asc(), decade_expr.asc())
        )
    ).all()

    decade_by_period: dict[str, dict[int, int]] = defaultdict(lambda: defaultdict(int))
    seen_decades: set[int] = set()
    for p, d, n in decade_rows:
        if d is None:
            continue
        p_iso = p.date().isoformat()
        dec = int(d)
        seen_decades.add(dec)
        decade_by_period[p_iso][dec] += int(n)

    decade_periods = sorted(decade_by_period)
    decade_series = [
        {
            "name": f"{dec}s",
            "values": [decade_by_period[p].get(dec, 0) for p in decade_periods],
        }
        for dec in sorted(seen_decades)
    ]

    return {
        "bucket": bucket,
        "genres": {"periods": genre_periods, "series": genre_series},
        "decades": {"periods": decade_periods, "series": decade_series},
    }


async def listening_habits(session: AsyncSession, scope: Scope) -> dict:
    order = (Listen.played_at, Listen.id)

    # 1. Sessions: split by SESSION_GAP (30 minutes)
    stream = _scope(
        select(
            Listen.id,
            Listen.played_at,
            Listen.artist,
            Listen.track_title,
            Listen.duration_sec,
            func.lag(Listen.played_at).over(order_by=order).label("prev_at"),
            func.lag(Listen.artist).over(order_by=order).label("prev_artist"),
            func.lag(Listen.track_title).over(order_by=order).label("prev_track"),
        ),
        scope,
    ).subquery()

    starts_session = func.coalesce((stream.c.played_at - stream.c.prev_at) > SESSION_GAP, True)
    numbered = select(
        stream,
        starts_session.label("is_start"),
        func.sum(cast(starts_session, Integer))
        .over(order_by=(stream.c.played_at, stream.c.id))
        .label("sess"),
    ).subquery()

    sessions = (
        select(
            numbered.c.sess,
            func.count().label("tracks"),
            func.extract(
                "epoch",
                func.max(numbered.c.played_at) - func.min(numbered.c.played_at),
            ).label("span_sec"),
            func.coalesce(func.sum(numbered.c.duration_sec), 0).label("sum_sec"),
        )
        .group_by(numbered.c.sess)
        .subquery()
    )
    sess_summary = (
        await session.execute(
            select(
                func.count().label("cnt"),
                func.avg(sessions.c.tracks).label("avg_tracks"),
                func.avg(
                    func.greatest(sessions.c.span_sec, sessions.c.sum_sec)
                ).label("avg_sec"),
            )
        )
    ).one()

    session_count = int(sess_summary.cnt or 0)
    avg_session_tracks = round(float(sess_summary.avg_tracks or 0.0), 1)
    avg_session_minutes = round(float(sess_summary.avg_sec or 0.0) / 60.0, 1)

    opener_rows = (
        await session.execute(
            select(
                numbered.c.track_title,
                numbered.c.artist,
                func.count().label("n"),
            )
            .where(numbered.c.is_start.is_(True))
            .group_by(numbered.c.track_title, numbered.c.artist)
            .order_by(func.count().desc(), numbered.c.track_title.asc(), numbered.c.artist.asc())
            .limit(_OPENER_LIMIT)
        )
    ).all()
    top_openers = [
        {"track": r[0], "artist": r[1], "count": int(r[2])}
        for r in opener_rows
    ]

    # 2. Repeat / binge streaks: consecutive plays of the same (artist, track)
    repeat_break = func.coalesce(
        or_(
            stream.c.artist != stream.c.prev_artist,
            stream.c.track_title != stream.c.prev_track,
            (stream.c.played_at - stream.c.prev_at) > timedelta(hours=2),
        ),
        True,
    )
    repeat_islands = select(
        stream.c.artist,
        stream.c.track_title,
        stream.c.played_at,
        func.sum(cast(repeat_break, Integer))
        .over(order_by=(stream.c.played_at, stream.c.id))
        .label("island"),
    ).subquery()

    repeat_rows = (
        await session.execute(
            select(
                repeat_islands.c.track_title,
                repeat_islands.c.artist,
                func.count().label("n"),
                func.min(repeat_islands.c.played_at).label("started_at"),
            )
            .group_by(
                repeat_islands.c.island,
                repeat_islands.c.track_title,
                repeat_islands.c.artist,
            )
            .having(func.count() >= _MIN_REPEAT_STREAK)
            .order_by(func.count().desc(), func.min(repeat_islands.c.played_at).desc())
            .limit(_REPEAT_LIMIT)
        )
    ).all()
    repeat_streaks = [
        {
            "track": r.track_title,
            "artist": r.artist,
            "count": int(r.n),
            "started_at": iso_in(r.started_at, scope.tz),
        }
        for r in repeat_rows
    ]

    # 3. Monthly discovery rate: % listens from artists first heard in that month
    local = func.timezone(scope.tz, Listen.played_at)
    month_col = func.date_trunc("month", local)
    first_artist_month = (
        bounded(
            select(
                Listen.artist.label("artist"),
                func.min(month_col).label("first_month"),
            ),
            scope,
        )
        .group_by(Listen.artist)
        .subquery()
    )
    disc_rows = (
        await session.execute(
            _scope(
                select(
                    month_col.label("m"),
                    func.count().label("total"),
                    func.count()
                    .filter(month_col == first_artist_month.c.first_month)
                    .label("new_n"),
                ),
                scope,
            )
            .join(first_artist_month, first_artist_month.c.artist == Listen.artist)
            .group_by(month_col)
            .order_by(month_col.desc())
            .limit(_DISCOVERY_MONTHS)
        )
    ).all()
    monthly_discovery = [
        {
            "month": r.m.strftime("%Y-%m"),
            "new_listens": int(r.new_n),
            "total_listens": int(r.total),
            "rate": round(int(r.new_n) / int(r.total), 4) if r.total else 0.0,
        }
        for r in reversed(disc_rows)
    ]

    return {
        "session_count": session_count,
        "avg_session_minutes": avg_session_minutes,
        "avg_session_tracks": avg_session_tracks,
        "top_openers": top_openers,
        "repeat_streaks": repeat_streaks,
        "monthly_discovery": monthly_discovery,
    }
