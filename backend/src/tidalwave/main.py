from __future__ import annotations

from contextlib import asynccontextmanager

import httpx
from fastapi import FastAPI
from starlette.middleware.cors import CORSMiddleware
from starlette.types import ASGIApp, Receive, Scope, Send

from tidalwave.db import make_engine, make_session_factory
from tidalwave.deps import get_settings
from tidalwave.lastfm.availability import LastfmAvailability
from tidalwave.routes import (
    admin,
    auth,
    compare,
    health,
    imports,
    listenbrainz,
    scrobble_tokens,
    share,
    share_page,
    spellings,
)
from tidalwave.routes.stats import make_stats_router
from tidalwave.stats.scope import own_scope, shared_scope


_LISTENBRAINZ = "/listenbrainz/"


class ApiCors:
    """CORS for the token-authenticated paths only. A share is public by its
    token, so any origin may read /shared/; scrobblers such as TidaLuna run
    inside another app's page and post to /listenbrainz/ with a token header.
    Everything else is tied to the session cookie and stays same-origin.

    A ListenBrainz root entered with a trailing slash into a client that adds
    "/1/..." itself arrives as /listenbrainz//1/..., which is folded here."""

    def __init__(self, app: ASGIApp) -> None:
        self.app = app
        self.shared = CORSMiddleware(app, allow_origins=["*"], allow_methods=["GET"])
        self.listenbrainz = CORSMiddleware(
            app,
            allow_origins=["*"],
            allow_methods=["GET", "POST", "OPTIONS"],
            allow_headers=["Authorization", "Content-Type"],
        )

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != "http":
            await self.app(scope, receive, send)
            return
        path: str = scope["path"]
        if path.startswith(_LISTENBRAINZ):
            rest = path[len(_LISTENBRAINZ):].lstrip("/")
            scope = {**scope, "path": _LISTENBRAINZ + rest}
            await self.listenbrainz(scope, receive, send)
        elif path.startswith("/shared/"):
            await self.shared(scope, receive, send)
        else:
            await self.app(scope, receive, send)


def create_app() -> FastAPI:
    settings = get_settings()
    engine = make_engine(settings)

    @asynccontextmanager
    async def lifespan(app: FastAPI):
        # Resources are created eagerly below (so ASGITransport tests work without
        # lifespan events). Lifespan only disposes them on shutdown.
        yield
        await engine.dispose()
        await app.state.http.aclose()

    app = FastAPI(title="tidalwave", lifespan=lifespan)
    app.state.engine = engine
    app.state.session_factory = make_session_factory(engine)
    app.state.http = httpx.AsyncClient(timeout=15.0)
    app.state.now_playing = {}
    app.state.lastfm_availability = LastfmAvailability()
    app.add_middleware(ApiCors)
    app.include_router(health.router)
    app.include_router(listenbrainz.router)
    app.include_router(scrobble_tokens.router)
    app.include_router(auth.router)
    app.include_router(admin.router)
    app.include_router(compare.router)
    app.include_router(spellings.router)
    app.include_router(imports.router)
    app.include_router(make_stats_router(own_scope), prefix="/stats")
    app.include_router(make_stats_router(shared_scope), prefix="/shared/{token}")
    app.include_router(share.router)
    app.include_router(share_page.router)
    return app


app = create_app()
