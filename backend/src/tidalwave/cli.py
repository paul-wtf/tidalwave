from __future__ import annotations

import argparse
import asyncio
import logging
import sys
from collections.abc import Sequence
from datetime import UTC, datetime
from typing import Literal, TypeVar

import httpx
from sqlalchemy import func, select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.auth.profiles import TidalIdInUse, attach_tidal
from tidalwave.config import Settings
from tidalwave.db import make_engine, make_session_factory, session_scope
from tidalwave.deezer.client import DeezerClient
from tidalwave.enrich.sources import (
    DeezerCovers,
    DeezerLengths,
    MusicBrainzCovers,
    MusicBrainzGenres,
    MusicBrainzLengths,
)
from tidalwave.ingest.covers import fill_missing_covers
from tidalwave.ingest.durations import fill_missing_durations
from tidalwave.ingest.tags import fill_missing_artist_tags
from tidalwave.ingest.years import fill_missing_album_years
from tidalwave.models.db import User
from tidalwave.musicbrainz.client import MusicBrainzClient
from tidalwave.reports.weekly import send_weekly_reports

Kind = Literal["lengths", "covers", "genres", "years"]
_ALL_KINDS: tuple[Kind, ...] = ("lengths", "covers", "genres", "years")

S = TypeVar("S")


def _setup_logging(settings: Settings) -> None:
    logging.basicConfig(level=settings.log_level)
    # httpx logs every request URL at INFO; Discord webhook URLs carry their token.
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
    kinds: Sequence[Kind] = _ALL_KINDS,
    user_id: int | None = None,
) -> dict[str, int]:
    """Fill in lengths, covers, genres and release years from MusicBrainz and
    Deezer, committing after each kind. ``limited`` applies the per-run budgets
    of the scheduled run; without it every item is looked up."""
    musicbrainz = MusicBrainzClient(http, base_url=settings.musicbrainz_url)
    deezer = DeezerClient(http, base_url=settings.deezer_url)
    budgets = (
        {
            "musicbrainz": settings.musicbrainz_budget,
            "deezer": settings.deezer_budget,
        }
        if limited else None
    )
    done: dict[str, int] = {}
    if "lengths" in kinds:
        done["lengths"] = await fill_missing_durations(
            session,
            _switched_on([MusicBrainzLengths(musicbrainz), DeezerLengths(deezer)], settings),
            budgets=budgets,
            user_id=user_id,
        )
        await session.commit()
    if "covers" in kinds:
        done["covers"] = await fill_missing_covers(
            session,
            _switched_on([MusicBrainzCovers(musicbrainz, http), DeezerCovers(deezer)], settings),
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
            _switched_on([MusicBrainzGenres(musicbrainz)], settings),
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


async def _enrich_once() -> None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with httpx.AsyncClient(timeout=15.0) as http, session_scope(factory) as session:
        _log_enrichment(await _enrich(session, http, settings, limited=True))


async def _backfill_kinds(kinds: Sequence[Kind], username: str | None = None) -> None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with httpx.AsyncClient(timeout=15.0) as http, session_scope(factory) as session:
        user_id: int | None = None
        if username is not None:
            user = (
                await session.execute(select(User).where(User.username == username))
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


def enrich() -> None:
    argparse.ArgumentParser(
        description=(
            "Look up missing track lengths, covers, genres and release years on"
            " MusicBrainz and Deezer, within the per-run budgets. Run every few minutes."
        )
    ).parse_args()
    asyncio.run(_enrich_once())


def backfill_enrichment() -> None:
    argparse.ArgumentParser(
        description=(
            "Look up every missing track length, cover, genre and release year on"
            " MusicBrainz and Deezer, without the per-run budgets of the scheduled run."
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


async def _link_tidal(
    session: AsyncSession, username: str, tidal_user_id: str, *, replace: bool = False
) -> str | None:
    """Connect the profile to the Tidal account; returns why it could not."""
    user = await session.scalar(
        select(User).where(func.lower(User.username) == username.lower())
    )
    if user is None:
        return f"no profile is named {username!r}"
    if user.tidal_user_id not in (None, tidal_user_id) and not replace:
        return (
            f"{user.username} is already connected to Tidal user {user.tidal_user_id};"
            " pass --replace to change that"
        )
    try:
        await attach_tidal(session, user, tidal_user_id)
    except TidalIdInUse:
        return f"Tidal user {tidal_user_id} belongs to another profile that has data"
    return None


async def _link_tidal_now(username: str, tidal_user_id: str, replace: bool) -> str | None:
    settings = Settings()
    _setup_logging(settings)
    factory = make_session_factory(make_engine(settings))
    async with session_scope(factory) as session:
        problem = await _link_tidal(session, username, tidal_user_id, replace=replace)
        if problem is None:
            await session.commit()
        return problem


def link_tidal() -> None:
    parser = argparse.ArgumentParser(
        description=(
            "Connect a profile from before Tidal sign-in to a Tidal account, for a user"
            " who can no longer open a session to do it from the banner."
        )
    )
    parser.add_argument("username")
    parser.add_argument("tidal_user_id")
    parser.add_argument(
        "--replace", action="store_true",
        help="connect the profile even if it is connected to another Tidal account",
    )
    args = parser.parse_args()
    problem = asyncio.run(_link_tidal_now(args.username, args.tidal_user_id, args.replace))
    if problem is not None:
        sys.exit(f"tidalwave-link-tidal: {problem}")
    print(f"{args.username} now signs in with Tidal user {args.tidal_user_id}")
