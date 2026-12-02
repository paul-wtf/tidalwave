from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from pydantic import BaseModel, Field
from sqlalchemy.ext.asyncio import AsyncSession

from tidalwave.auth.session import current_user
from tidalwave.deps import get_session
from tidalwave.models.db import User
from tidalwave.spellings.service import (
    MergeError,
    album_suggestions,
    list_album_merges,
    list_merges,
    list_track_merges,
    merge_albums,
    merge_spellings,
    merge_tracks,
    suggestions,
    track_suggestions,
    unmerge,
    unmerge_album,
    unmerge_track,
)

router = APIRouter(prefix="/merges", tags=["merges"])


class MergeCreate(BaseModel):
    canonical: str = Field(max_length=500)
    variants: list[str] = Field(max_length=50)


class ScopedMergeCreate(BaseModel):
    artist: str = Field(max_length=500)
    canonical: str = Field(max_length=500)
    variants: list[str] = Field(max_length=50)


async def _overview(session: AsyncSession, user_id: int) -> dict:
    return {
        "suggestions": await suggestions(session, user_id),
        "merges": await list_merges(session, user_id),
    }


async def _album_overview(session: AsyncSession, user_id: int) -> dict:
    return {
        "suggestions": await album_suggestions(session, user_id),
        "merges": await list_album_merges(session, user_id),
    }


async def _track_overview(session: AsyncSession, user_id: int) -> dict:
    return {
        "suggestions": await track_suggestions(session, user_id),
        "merges": await list_track_merges(session, user_id),
    }


@router.get("")
async def spellings(
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    return await _overview(session, user.id)


@router.post("", status_code=201)
async def create_merge(
    body: MergeCreate,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    try:
        await merge_spellings(session, user.id, body.canonical, body.variants)
    except MergeError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return await _overview(session, user.id)


@router.delete("")
async def remove_merge(
    canonical: str,
    variant: str | None = None,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    if await unmerge(session, user.id, canonical, variant) == 0:
        raise HTTPException(status_code=404, detail="No such merge")
    return await _overview(session, user.id)


@router.get("/albums")
async def get_album_merges(
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    return await _album_overview(session, user.id)


@router.post("/albums", status_code=201)
async def create_album_merge(
    body: ScopedMergeCreate,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    try:
        await merge_albums(session, user.id, body.artist, body.canonical, body.variants)
    except MergeError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return await _album_overview(session, user.id)


@router.delete("/albums")
async def remove_album_merge(
    artist: str,
    canonical: str,
    variant: str | None = None,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    if await unmerge_album(session, user.id, artist, canonical, variant) == 0:
        raise HTTPException(status_code=404, detail="No such merge")
    return await _album_overview(session, user.id)


@router.get("/tracks")
async def get_track_merges(
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    return await _track_overview(session, user.id)


@router.post("/tracks", status_code=201)
async def create_track_merge(
    body: ScopedMergeCreate,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    try:
        await merge_tracks(session, user.id, body.artist, body.canonical, body.variants)
    except MergeError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return await _track_overview(session, user.id)


@router.delete("/tracks")
async def remove_track_merge(
    artist: str,
    canonical: str,
    variant: str | None = None,
    user: User = Depends(current_user),
    session: AsyncSession = Depends(get_session),
) -> dict:
    if await unmerge_track(session, user.id, artist, canonical, variant) == 0:
        raise HTTPException(status_code=404, detail="No such merge")
    return await _track_overview(session, user.id)
