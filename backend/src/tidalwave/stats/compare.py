from __future__ import annotations

from sqlalchemy import func, select
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.models.db import ArtistTags, Listen
from tidalwave.spellings.normalize import spelling_key, track_key
from tidalwave.stats.queries import _scope, top_tags
from tidalwave.stats.scope import Scope


async def artist_counts(session: AsyncSession, scope: Scope) -> dict[str, int]:
    stmt = _scope(select(Listen.artist, func.count()), scope).group_by(Listen.artist)
    return {artist: int(n) for artist, n in (await session.execute(stmt)).all()}


async def track_counts(session: AsyncSession, scope: Scope) -> dict[tuple[str, str], int]:
    stmt = _scope(select(Listen.artist, Listen.track_title, func.count()), scope).group_by(
        Listen.artist, Listen.track_title
    )
    return {(artist, track): int(n) for artist, track, n in (await session.execute(stmt)).all()}


async def album_counts(session: AsyncSession, scope: Scope) -> dict[tuple[str, str], int]:
    stmt = (
        _scope(select(Listen.artist, Listen.album, func.count()), scope)
        .where(Listen.album.is_not(None))
        .group_by(Listen.artist, Listen.album)
    )
    return {
        (artist, album): int(n)
        for artist, album, n in (await session.execute(stmt)).all()
        if album is not None
    }


async def genre_counts(session: AsyncSession, scope: Scope) -> dict[str, int]:
    tag = func.unnest(top_tags()).label("genre")
    stmt = (
        _scope(select(tag, func.count()).select_from(Listen), scope)
        .join(ArtistTags, ArtistTags.artist == Listen.artist)
        .where(func.cardinality(ArtistTags.tags) > 0)
        .group_by(tag)
    )
    return {str(g): int(n) for g, n in (await session.execute(stmt)).all() if g}


Side = dict[str, tuple[str, int]]
PairSide = dict[tuple[str, str], tuple[str, str, int]]


def _by_spelling(counts: dict[str, int]) -> Side:
    """Listen counts per spelling key, under the side's most played spelling."""
    groups: dict[str, list[tuple[str, int]]] = {}
    for artist, n in counts.items():
        if n > 0:
            groups.setdefault(spelling_key(artist), []).append((artist, n))
    return {
        key: (min(names, key=lambda r: (-r[1], r[0]))[0], sum(n for _, n in names))
        for key, names in groups.items()
    }


def _by_pair_key(counts: dict[tuple[str, str], int]) -> PairSide:
    groups: dict[tuple[str, str], list[tuple[str, str, int]]] = {}
    for (artist, item), n in counts.items():
        if n > 0:
            key = (spelling_key(artist), track_key(item))
            groups.setdefault(key, []).append((artist, item, n))
    out: PairSide = {}
    for key, entries in groups.items():
        best_artist, best_item, _ = min(entries, key=lambda r: (-r[2], r[0], r[1]))
        out[key] = (best_artist, best_item, sum(r[2] for r in entries))
    return out


def _only(side: Side, other: Side, limit: int) -> list[dict]:
    rows = sorted(
        (named for key, named in side.items() if key not in other),
        key=lambda r: (-r[1], r[0]),
    )
    return [{"artist": a, "count": n} for a, n in rows[:limit]]


def compare(you: dict[str, int], partner: dict[str, int], *, limit: int) -> dict:
    """Overlap is the sum, over all artists, of the smaller of the two listen
    shares: 1 for the same distribution, 0 for no artist in common. Artists
    match by spelling key, and each side keeps its own spelling."""
    mine = _by_spelling(you)
    theirs = _by_spelling(partner)
    total_you = sum(n for _, n in mine.values())
    total_partner = sum(n for _, n in theirs.values())
    common = [key for key in mine if key in theirs]
    overlap: float | None = None
    shared: list[dict] = []
    if total_you and total_partner:

        def common_share(key: str) -> float:
            return min(mine[key][1] / total_you, theirs[key][1] / total_partner)

        overlap = sum(common_share(k) for k in common)
        ranked = sorted(
            common,
            key=lambda k: (-common_share(k), -(mine[k][1] + theirs[k][1]), mine[k][0]),
        )
        shared = [
            {"artist": mine[k][0], "you": mine[k][1], "partner": theirs[k][1]}
            for k in ranked[:limit]
        ]
    return {
        "overlap": overlap,
        "listens": {"you": total_you, "partner": total_partner},
        "shared_artists": len(common),
        "shared": shared,
        "only_you": _only(mine, theirs, limit),
        "only_partner": _only(theirs, mine, limit),
    }


def _compare_pairs(
    you: dict[tuple[str, str], int],
    partner: dict[tuple[str, str], int],
    *,
    field: str,
    limit: int,
) -> list[dict]:
    mine = _by_pair_key(you)
    theirs = _by_pair_key(partner)
    total_you = sum(v[2] for v in mine.values())
    total_partner = sum(v[2] for v in theirs.values())
    if not total_you or not total_partner:
        return []
    common = [k for k in mine if k in theirs]
    ranked = sorted(
        common,
        key=lambda k: (
            -min(mine[k][2] / total_you, theirs[k][2] / total_partner),
            -(mine[k][2] + theirs[k][2]),
            mine[k][1],
            mine[k][0],
        ),
    )
    return [
        {
            field: mine[k][1],
            "artist": mine[k][0],
            "you": mine[k][2],
            "partner": theirs[k][2],
        }
        for k in ranked[:limit]
    ]


def compare_tracks(
    you: dict[tuple[str, str], int], partner: dict[tuple[str, str], int], *, limit: int
) -> list[dict]:
    return _compare_pairs(you, partner, field="track", limit=limit)


def compare_albums(
    you: dict[tuple[str, str], int], partner: dict[tuple[str, str], int], *, limit: int
) -> list[dict]:
    return _compare_pairs(you, partner, field="album", limit=limit)


def compare_genres(
    you: dict[str, int], partner: dict[str, int], *, limit: int
) -> list[dict]:
    total_you = sum(you.values())
    total_partner = sum(partner.values())
    if not total_you or not total_partner:
        return []
    common = [g for g in you if g in partner and you[g] > 0 and partner[g] > 0]
    ranked = sorted(
        common,
        key=lambda g: (
            -min(you[g] / total_you, partner[g] / total_partner),
            -(you[g] + partner[g]),
            g,
        ),
    )
    return [
        {"genre": g, "you": you[g], "partner": partner[g]}
        for g in ranked[:limit]
    ]
