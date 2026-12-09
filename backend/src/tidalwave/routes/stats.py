from __future__ import annotations

from dataclasses import replace
from datetime import UTC, datetime
from typing import Literal

from fastapi import APIRouter, Depends, HTTPException, Path, Query, Request
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.deps import get_lastfm_client, get_session
from tidalwave.imports.service import source_summary
from tidalwave.lastfm.client import LastfmClient
from tidalwave.stats import details, insights, queries
from tidalwave.stats import album_runs as album_run_queries
from tidalwave.stats import decades as decade_queries
from tidalwave.stats import genres as genre_queries
from tidalwave.stats import habits as habit_queries
from tidalwave.stats import race as race_queries
from tidalwave.stats import search as search_queries
from tidalwave.stats import year as year_queries
from tidalwave.stats.now_playing import now_playing as fetch_now_playing
from tidalwave.stats.scope import Scope, previous_range


def _found(detail: dict | None) -> dict:
    if detail is None:
        raise HTTPException(status_code=404, detail="Not found")
    return detail


def _genre(genre: str | None = None) -> str | None:
    return genre.strip().lower() if genre is not None else None


def make_stats_router(scope_dep) -> APIRouter:
    router = APIRouter(tags=["stats"])

    @router.get("/top-artists")
    async def top_artists(
        limit: int = Query(20, ge=1, le=500),
        genre: str | None = Depends(_genre),
        sort: queries.SortBy = "listens",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await queries.top_artists(session, scope, limit=limit, genre=genre, sort=sort)

    @router.get("/top-tracks")
    async def top_tracks(
        limit: int = Query(20, ge=1, le=500),
        artist: str | None = None,
        album: str | None = None,
        track: str | None = None,
        sort: queries.SortBy = "listens",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await queries.top_tracks(
            session, scope, limit=limit, artist=artist, album=album, track=track, sort=sort
        )

    @router.get("/top-albums")
    async def top_albums(
        limit: int = Query(20, ge=1, le=500),
        artist: str | None = None,
        album: str | None = None,
        track: str | None = None,
        sort: queries.SortBy = "listens",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await queries.top_albums(
            session, scope, limit=limit, artist=artist, album=album, track=track, sort=sort
        )

    @router.get("/clock")
    async def clock(
        artist: str | None = None,
        album: str | None = None,
        track: str | None = None,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[int]:
        return await queries.listening_clock(
            session, scope, artist=artist, album=album, track=track
        )

    @router.get("/weekday")
    async def weekday(
        artist: str | None = None,
        album: str | None = None,
        track: str | None = None,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[int]:
        return await queries.listening_weekday(
            session, scope, artist=artist, album=album, track=track
        )

    @router.get("/hour-weekday")
    async def hour_weekday(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[list[int]]:
        return await queries.listening_hour_weekday(session, scope)

    @router.get("/history")
    async def history(
        bucket: Literal["day", "week", "month"] = "day",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await queries.listens_over_time(session, scope, bucket=bucket)

    @router.get("/recent")
    async def recent(
        limit: int = Query(50, ge=1, le=500),
        artist: str | None = None,
        album: str | None = None,
        track: str | None = None,
        before_played_at: datetime | None = None,
        before_id: int | None = None,
        source: queries.ListenSource | None = None,
        q: str | None = Query(None, max_length=200),
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await queries.recent_listens(
            session,
            scope,
            limit=limit,
            artist=artist,
            album=album,
            track=track,
            before_played_at=before_played_at,
            before_id=before_id,
            source=source,
            q=q,
        )

    @router.get("/metrics-over-time")
    async def metrics_over_time(
        bucket: Literal["day", "week", "month"] = "day",
        artist: str | None = None,
        album: str | None = None,
        track: str | None = None,
        genre: str | None = Depends(_genre),
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await queries.metrics_over_time(
            session, scope, bucket=bucket, artist=artist, album=album, track=track, genre=genre
        )

    @router.get("/summary")
    async def summary(
        compare: bool = False,
        calendar: Literal["week", "month", "year"] | None = None,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        current = await queries.summary_stats(session, scope)
        if not compare:
            return current
        previous = None
        if scope.since is not None and not scope.shared:
            since, until = previous_range(
                scope.tz, scope.since, scope.until, calendar, datetime.now(UTC)
            )
            previous = await queries.summary_stats(
                session, replace(scope, since=since, until=until)
            )
        return {**current, "previous": previous}

    @router.get("/years")
    async def years(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await year_queries.years(session, scope)

    @router.get("/year/{year}")
    async def year_in_review(
        year: int = Path(ge=1900, le=2999),
        sort: queries.SortBy = "listens",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        scoped = year_queries.year_scope(scope, year)
        if scoped is None:
            raise HTTPException(status_code=404, detail="This share does not cover that year")
        return await year_queries.year_in_review(
            session, scoped, year, compare=not scope.shared, sort=sort
        )

    @router.get("/sources")
    async def sources(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await source_summary(session, scope)

    @router.get("/artist")
    async def artist_detail(
        artist: str,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return _found(await details.artist_detail(session, scope, artist))

    @router.get("/album")
    async def album_detail(
        artist: str,
        album: str,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return _found(await details.album_detail(session, scope, artist, album))

    @router.get("/track")
    async def track_detail(
        artist: str,
        track: str,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return _found(await details.track_detail(session, scope, artist, track))

    @router.get("/genres")
    async def genres(
        limit: int = Query(20, ge=1, le=500),
        sort: queries.SortBy = "listens",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await genre_queries.genres(session, scope, limit=limit, sort=sort)

    @router.get("/genre")
    async def genre_detail(
        genre: str,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return _found(await genre_queries.genre_detail(session, scope, genre))

    @router.get("/artist-race")
    async def artist_race(
        bucket: Literal["day", "week", "month"] | None = None,
        limit: int = Query(10, ge=1, le=50),
        sort: queries.SortBy = "listens",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await race_queries.artist_race(
            session, scope, bucket=bucket, limit=limit, sort=sort
        )

    @router.get("/album-runs")
    async def album_runs(
        limit: int = Query(20, ge=1, le=500),
        artist: str | None = None,
        album: str | None = None,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await album_run_queries.album_runs(
            session, scope, limit=limit, artist=artist, album=album
        )

    @router.get("/decades")
    async def decades(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await decade_queries.decades(session, scope)

    @router.get("/discoveries")
    async def discoveries(
        limit: int = Query(20, ge=1, le=500),
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await insights.discoveries(session, scope, limit=limit)

    @router.get("/on-this-day")
    async def on_this_day(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> list[dict]:
        return await insights.on_this_day(session, scope)

    @router.get("/records")
    async def records(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await insights.records(session, scope)

    @router.get("/milestones")
    async def milestones(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await insights.milestones(session, scope)

    @router.get("/heatmap")
    async def heatmap(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await insights.heatmap(session, scope)

    @router.get("/taste-evolution")
    async def taste_evolution(
        bucket: Literal["month", "year"] = "month",
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await habit_queries.taste_evolution(session, scope, bucket=bucket)

    @router.get("/habits")
    async def habits(
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await habit_queries.listening_habits(session, scope)

    @router.get("/search")
    async def search(
        q: str = Query(max_length=200),
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
    ) -> dict:
        return await search_queries.search(session, scope, q)

    @router.get("/scope")
    async def scope_info(scope: Scope = Depends(scope_dep)) -> dict:
        return {
            "floor": scope.floor.isoformat() if scope.floor is not None else None,
            "ceiling": scope.ceiling.isoformat() if scope.ceiling is not None else None,
            "tz": scope.tz,
        }

    @router.get("/now-playing")
    async def now_playing(
        request: Request,
        scope: Scope = Depends(scope_dep),
        session: AsyncSession = Depends(get_session),
        client: LastfmClient = Depends(get_lastfm_client),
    ) -> dict | None:
        if scope.shared and not scope.include_now_playing:
            return None
        return await fetch_now_playing(
            request.app.state.now_playing,
            session,
            client,
            scope.user_id,
            request.app.state.lastfm_availability,
        )

    return router
