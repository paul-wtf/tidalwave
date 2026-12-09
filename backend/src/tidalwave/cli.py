from __future__ import annotations

import argparse
import asyncio
import logging
from collections.abc import Sequence
from datetime import UTC, datetime
from typing import Literal, TypeVar

import httpx
from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.config import Settings
from tidalwave.db import make_engine, make_session_factory, session_scope
from tidalwave.deezer.client import DeezerClient
from tidalwave.enrich.sources import (
    DeezerCovers,
    DeezerLengths,
    LastfmCovers,
    LastfmGenres,
    LastfmLengths,
    MusicBrainzCovers,
    MusicBrainzGenres,
    MusicBrainzLengths,
)
from tidalwave.ingest.covers import fill_missing_covers
from tidalwave.ingest.durations import fill_missing_durations
from tidalwave.ingest.poller import poll_all_users
from tidalwave.ingest.service import backfill_user
from tidalwave.ingest.tags import fill_missing_artist_tags
from tidalwave.ingest.years import fill_missing_album_years
from tidalwave.lastfm.client import LastfmClient
from tidalwave.models.db import User
from tidalwave.musicbrainz.client import MusicBrainzClient
from tidalwave.reports.weekly import send_weekly_reports

# Last.fm lookups per kind in one poll run, so the 5-minute job stays bounded.
_POLL_LASTFM_BUDGET = 50

Kind = Literal["lengths", "covers", "genres", "years"]
_ALL_KINDS: tuple[Kind, ...] = ("lengths", "covers", "genres", "years")

S = TypeVar("S")


def _client(http: httpx.AsyncClient, settings: Settings) -> LastfmClient:
    return LastfmClient(http, api_key=settings.lastfm_api_key, api_secret=settings.lastfm_api_secret)


def _setup_logging(settings: Settings) -> None:
    logging.basicConfig(level=settings.log_level)
    # httpx logs every request URL at INFO; Last.fm URLs carry the API key and
    # the user's session key, Discord webhook URLs their token.
    logging.getLogger("httpx").setLevel(logging.WARNING)
    logging.getLogger("httpcore").setLevel(logging.WARNING)


def _switched_on(sources: Sequence[S], settings: Settings) -> list[S]:
    off = {
        name for name, budget in
        (("musicbrainz", settings.musicbrainz_budget), ("deezer", settings.deezer_budget))
        if budget == 0
    }
    return [s for s in sources if getattr(s, "name") not in off]


async def _enrich(
    session: AsyncSession,
    http: httpx.AsyncClient,
    settings: Settings,
    *,
    limited: bool,
    lastfm: bool = True,
    kinds: Sequence[Kind] = _ALL_KINDS,
    user_id: int | None = None,
) -> dict[str, int]:
    """Fill in lengths, covers, genres and release years from Last.fm, MusicBrainz
    and Deezer, committing after each kind. ``limited`` applies the per-run
    budgets of the poll; without it every item is looked up."""
    lfm = [_client(http, settings)] if lastfm else []
    musicbrainz = MusicBrainzClient(http, base_url=settings.musicbrainz_url)
    deezer = DeezerClient(http, base_url=settings.deezer_url)
    budgets = (
        {
            "lastfm": _POLL_LASTFM_BUDGET,
            "musicbrainz": settings.musicbrainz_budget,
            "deezer": settings.deezer_budget,
        }
        if limited else None
    )
    done: dict[str, int] = {}
    if "lengths" in kinds:
        done["lengths"] = await fill_missing_durations(
            session,
            _switched_on([*map(LastfmLengths, lfm), MusicBrainzLengths(musicbrainz),
                          DeezerLengths(deezer)], settings),
            budgets=budgets,
            user_id=user_id,
        )
        await session.commit()
    if "covers" in kinds:
        done["covers"] = await fill_missing_covers(
            session,
            _switched_on([*map(LastfmCovers, lfm), MusicBrainzCovers(musicbrainz, http),
                          DeezerCovers(deezer)], settings),
            budgets=budgets,
        )
        await session.commit()
    if "genres" in kinds:
        # A MusicBrainz genre lookup takes at least two requests: the search and the
        # artist, plus a second search for a joined name like "A, B".
        genre_budgets = (
            {**budgets, "musicbrainz": settings.musicbrainz_budget // 2}
            if budgets is not None else None
        )
        done["genres"] = await fill_missing_artist_tags(
            session,
            _switched_on([*map(LastfmGenres, lfm), MusicBrainzGenres(musicbrainz)], settings),
            budgets=genre_budgets,
        )
        await session.commit()
    if "years" in kinds and settings.musicbrainz_budget > 0:
        done["years"] = await fill_missing_album_years(
            session, musicbrainz, max_albums=settings.musicbrainz_budget if limited else None
        )
        await session.commit()
    return done


def _log_enrichment(done: dict[str, int]) -> None:
    log = logging.getLogger("tidalwave")
    for kind, count in done.items():
        if count:
            log.info("looked up %s: %s", kind, count)


async def _poll() -> None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with httpx.AsyncClient(timeout=15.0) as http, session_scope(factory) as session:
        report = await poll_all_users(session, _client(http, settings))
        # What Last.fm delivered is saved before the slow lookups start, so that
        # a run cut short there loses no listens.
        await session.commit()
        logging.getLogger("tidalwave").info("poll report: %s", report)
        lastfm = not report or any(status != "unavailable" for status in report.values())
        _log_enrichment(await _enrich(session, http, settings, limited=True, lastfm=lastfm))


async def _backfill(username: str) -> None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with httpx.AsyncClient(timeout=15.0) as http, session_scope(factory) as session:
        user = (
            await session.execute(select(User).where(User.lastfm_username == username))
        ).scalar_one()
        inserted = await backfill_user(session, _client(http, settings), user)
        await session.commit()
        logging.getLogger("tidalwave").info("backfilled %s listens for %s", inserted, username)


async def _backfill_kinds(kinds: Sequence[Kind], username: str | None = None) -> None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with httpx.AsyncClient(timeout=15.0) as http, session_scope(factory) as session:
        user_id: int | None = None
        if username is not None:
            user = (
                await session.execute(select(User).where(User.lastfm_username == username))
            ).scalar_one()
            user_id = user.id
        _log_enrichment(
            await _enrich(session, http, settings, limited=False, kinds=kinds, user_id=user_id)
        )


async def _backfill_enrichment() -> None:
    await _backfill_kinds(_ALL_KINDS)


async def _weekly_report() -> None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with httpx.AsyncClient(timeout=15.0) as http, session_scope(factory) as session:
        report = await send_weekly_reports(
            session, http, now=datetime.now(UTC), base_url=settings.public_base_url
        )
        logging.getLogger("tidalwave").info("weekly report: %s", report)


def poll() -> None:
    asyncio.run(_poll())


def backfill() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("username")
    args = parser.parse_args()
    asyncio.run(_backfill(args.username))


def backfill_enrichment() -> None:
    argparse.ArgumentParser(
        description=(
            "Look up every missing track length, cover, genre and release year on"
            " Last.fm, MusicBrainz and Deezer, without the per-run budgets of the poll."
        )
    ).parse_args()
    asyncio.run(_backfill_enrichment())


def backfill_durations() -> None:
    parser = argparse.ArgumentParser(
        description="Resolve missing track lengths (all users, or one)."
    )
    parser.add_argument("username", nargs="?", default=None)
    args = parser.parse_args()
    asyncio.run(_backfill_kinds(("lengths",), args.username))


def backfill_covers() -> None:
    argparse.ArgumentParser(description="Look up missing album covers.").parse_args()
    asyncio.run(_backfill_kinds(("covers",)))


def backfill_tags() -> None:
    argparse.ArgumentParser(description="Look up missing artist genres.").parse_args()
    asyncio.run(_backfill_kinds(("genres",)))


def backfill_years() -> None:
    argparse.ArgumentParser(
        description="Look up missing album release years on MusicBrainz, one per second."
    ).parse_args()
    asyncio.run(_backfill_kinds(("years",)))


def weekly_report() -> None:
    argparse.ArgumentParser(
        description=(
            "Post last week's listening to the Discord webhook of every user whose"
            " Monday has reached 08:00 and who has not had that week's report. Run hourly."
        )
    ).parse_args()
    asyncio.run(_weekly_report())
