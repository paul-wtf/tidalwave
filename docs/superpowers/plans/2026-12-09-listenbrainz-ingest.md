# Direct Scrobbling and Last.fm-free Enrichment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** tidalwave accepts ListenBrainz-format scrobbles from TidaLuna and Pano Scrobbler, and resolves track lengths, covers and genres from MusicBrainz and Deezer now that Last.fm reads need Pro.

**Architecture:** A token-authenticated `/listenbrainz/1/*` router writes listens (`source = "scrobble"`) and a now-playing row. Enrichment becomes a chain of sources (Last.fm, MusicBrainz, Deezer) behind one small protocol per kind (length, cover, genres). Each cache row remembers which sources were asked. Last.fm error 33 is a first-class "unavailable" state.

**Tech Stack:** FastAPI, SQLAlchemy 2 async, asyncpg, Alembic, httpx, respx, pytest-asyncio; SvelteKit 2 with Svelte 5 runes, vitest, Testing Library.

**Spec:** `docs/superpowers/specs/2026-12-09-listenbrainz-ingest-design.md`

## Global Constraints

- All code, comments, commit messages and UI copy in English. Comments only where a reader cannot derive the point from the code.
- Commits: Conventional Commits (`feat(<area>): …`, `fix(<area>): …`, `chore: …`), body wrapped at 72. No `Co-Authored-By`, no tool attribution of any kind.
- The repository is public: no names, counts or track titles from a real user's history in code, tests, fixtures, commits or the PR.
- Listen source value for submissions: `"scrobble"` (fits `String(16)`). UI label: `"Scrobbler"`.
- Token format: `str(uuid.uuid4())`. Stored as `hashlib.sha256(token.encode()).hexdigest()`.
- Submitted length accepted when `1 <= seconds <= 10800`. Fallback-matched length accepted when `30 <= seconds <= 10800`.
- `import` submissions carry at most 1000 listens. `single` and `playing_now` carry exactly 1.
- Dedup window: `tidalwave.imports.service.DEDUP_WINDOW` (10 minutes); matching with `track_key` and `spelling_key` from `tidalwave.spellings.normalize`.
- Now-playing expiry without a length: 10 minutes.
- Last.fm skip after error 33 (now playing, manual sync): 3600 seconds.
- MusicBrainz: `MIN_INTERVAL = 1.1` s spacing (exists). Deezer: `MIN_INTERVAL = 0.11` s spacing, quota error is JSON `{"error": {"code": 4, …}}`.
- Budgets: `musicbrainz_budget` default changes from 30 to 20 and counts *MusicBrainz requests per kind per run* for lengths, covers and genres (years keep their meaning: albums per run). New `deezer_budget` default 100, items per kind per run.
- Source names used in `sources_asked`: `"lastfm"`, `"musicbrainz"`, `"deezer"`.
- Dev machine `devpod`: no container runtime. Postgres 16 runs from nix (Task 0). Large scratch output goes to `~/.cache/scratch/<topic>`, never `/tmp`.
- Backend checks: `uv run ruff check src tests`, `uv run mypy src`, `uv run pytest`. Frontend checks: `pnpm check`, `pnpm test`, plus the openapi drift check (Task 14).

## Review Focus

1. **A track played twice in a row through one client** must count twice. Test in Task 11: `test_repeat_play_through_same_token_is_kept`.
2. **Pano's lower-case `token` scheme and a root with doubled slash from TidaLuna** must authenticate and route. Tests in Task 12: `test_validate_token_accepts_lowercase_scheme`, `test_doubled_slash_reaches_submit`.
3. **A merged spelling** (user merged "Artist A, Artist B" into "Artist A") must apply to submitted listens and now playing, the way it does for Last.fm. Tests in Task 11 `test_submission_uses_merge_aliases` and Task 12 `test_now_playing_uses_merge_aliases`.
4. **A deleted token** must stop working immediately. Listens it wrote stay, with `scrobble_token_id` NULL. Test in Task 10: `test_deleted_token_is_rejected_and_listens_stay`.
5. **Last.fm returns 33 for one user mid-poll** must not mark them disconnected or abort the other users' work. Test in Task 5: `test_poll_reports_unavailable_without_disconnecting`.

---

### Task 0: Local toolchain and test database

**Files:** none committed.

- [ ] **Step 1: Start Postgres 16 from nix in `~/.cache/scratch/tw-pg`**

```bash
mkdir -p ~/.cache/scratch/tw-pg
nix shell nixpkgs#postgresql_16 -c bash -c '
  [ -f ~/.cache/scratch/tw-pg/data/PG_VERSION ] || initdb -D ~/.cache/scratch/tw-pg/data -U postgres --auth=trust
  pg_ctl -D ~/.cache/scratch/tw-pg/data -l ~/.cache/scratch/tw-pg/log -o "-p 5432 -k $HOME/.cache/scratch/tw-pg -c listen_addresses=localhost" start
  psql -h localhost -U postgres -c "CREATE ROLE tidalwave LOGIN SUPERUSER PASSWORD '"'"'tidalwave'"'"'" || true
  psql -h localhost -U postgres -c "CREATE DATABASE tidalwave OWNER tidalwave" || true'
```

- [ ] **Step 2: Backend baseline passes**

Run (from `backend/`): `nix shell nixpkgs#uv nixpkgs#python312 -c uv run pytest -q`
Expected: all pass. If greenlet fails to load, export `LD_LIBRARY_PATH` to a nix gcc lib dir (`$(nix eval --raw nixpkgs#stdenv.cc.cc.lib)/lib`) and rerun.

- [ ] **Step 3: Frontend baseline passes**

Run (from `frontend/`): `nix shell nixpkgs#nodejs_24 nixpkgs#pnpm -c bash -c 'pnpm install --frozen-lockfile && pnpm check && pnpm test'`
Expected: all pass.

---

### Task 1: Schema

**Files:**
- Modify: `backend/src/tidalwave/models/db.py`
- Create: `backend/migrations/versions/e7d3a1c95b20_direct_scrobbling.py` (down_revision `d4e81a3c9f02`)
- Test: `backend/tests/test_migrations.py` (existing chain test covers up/down), `backend/tests/models/test_scrobble_models.py`

**Interfaces:**
- Produces:
  - `class ScrobbleToken(Base)`: table `scrobble_tokens`. Columns: `id` int pk, `user_id` FK users ON DELETE CASCADE not null indexed, `label` Text nullable, `token_hash` String(64) not null unique (`uq_scrobble_token_hash`), `created_at` timestamptz default now(), `last_used_at` timestamptz nullable.
  - `class NowPlaying(Base)`: table `now_playing`. Columns: `user_id` int pk FK users ON DELETE CASCADE, `artist` Text, `track` Text, `album` Text nullable, `started_at` timestamptz, `expires_at` timestamptz. All but album not null.
  - `Listen.scrobble_token_id: Mapped[int | None]`: FK `scrobble_tokens.id` ON DELETE SET NULL, nullable.
  - `sources_asked: Mapped[list[str]]` on `TrackDuration`, `AlbumArt`, `ArtistTags`: `ARRAY(Text)`, not null, `server_default=text("'{}'")`.
- The migration's `upgrade()` sets `sources_asked = '{lastfm}'` on every existing row of the three tables. Every existing row was written after a Last.fm answer.

- [ ] **Step 1: Write the failing model test**

`test_token_cascade_and_listen_set_null`: create user, token, listen with `scrobble_token_id`. Delete the token: listen remains with `scrobble_token_id is None`. Delete the user: token rows gone.
`test_sources_asked_defaults_to_empty`: insert `TrackDuration(artist="A", track_title="T", duration_sec=None)`, flush, refresh: `sources_asked == []`.

- [ ] **Step 2: Run it, expect FAIL** (`ImportError: ScrobbleToken`)

Run: `uv run pytest tests/models/test_scrobble_models.py -v`

- [ ] **Step 3: Add the models and the migration**

The migration mirrors the models exactly (the chain test compares schemas after downgrade and upgrade). `downgrade()` drops in reverse.

- [ ] **Step 4: Run model and migration tests, expect PASS**

Run: `uv run pytest tests/models/test_scrobble_models.py tests/test_migrations.py -v`

- [ ] **Step 5: Commit** `feat(db): add scrobble tokens, now playing and lookup bookkeeping`

---

### Task 2: Match rules

**Files:**
- Create: `backend/src/tidalwave/enrich/__init__.py`, `backend/src/tidalwave/enrich/matching.py`
- Test: `backend/tests/enrich/test_matching.py`

**Interfaces:**
- Produces:

```python
@dataclass(frozen=True, slots=True)
class Wanted:
    artist: str                   # stored (canonical) artist, as written
    artists: tuple[str, ...]      # stored artist and raw artist, each split on ", ", deduplicated, original order
    title: str
    album: str | None

@dataclass(frozen=True, slots=True)
class TrackCandidate:
    title: str
    artists: tuple[str, ...]      # credited artists as the source lists them
    albums: tuple[str, ...]       # release / album titles the track appears on
    length_sec: int | None
    score: int                    # source's own relevance, higher first
    full_credits: bool            # True when `artists` is the complete credit (MusicBrainz), False for Deezer search

def wanted_for(artist: str, artist_raw: str | None, title: str, album: str | None) -> Wanted
def title_key(title: str) -> str
def album_key(album: str) -> str
def name_key(name: str) -> str
def accepts(wanted: Wanted, c: TrackCandidate) -> bool
def pick_length(wanted: Wanted, candidates: Sequence[TrackCandidate]) -> int | None
def accepts_album(wanted_artists: tuple[str, ...], album: str, c_title: str, c_artists: tuple[str, ...]) -> bool
```

- Rules (spec, "Enrichment"):
  - `title_key`: NFKD, drop combining marks, casefold, `_UNDECOMPOSED` table from `spellings.normalize`. Remove bracketed or parenthesised parts whose first word is `feat`, `ft`, `featuring`, `with` or `from`. Collapse every non-word run to one space, strip. Remix, mix, version, live, extended parts stay.
  - `album_key`: `title_key` plus removal of bracketed parts containing `deluxe`, `remaster`, `remastered`, `expanded`, `edition`, `anniversary`, `bonus`.
  - `name_key`: like `title_key` without the bracket removal.
  - `accepts`: `title_key` equal. Some `name_key` of `c.artists` equals some `name_key` of `wanted.artists`. `length_sec` in `[30, 10800]`. If `wanted.album` is not None: some `album_key(c.albums[i]) == album_key(wanted.album)`. If `wanted.album` is None and `len(wanted.artists) > 1`: `c.full_credits` is True and every wanted artist's `name_key` is among the candidate's.
  - `pick_length`: candidates in descending `score`, first five only. Among those `accepts` passes, return the most common `length_sec`; ties go to the one reached first. None when none passes.
  - `accepts_album`: `album_key` equal and an artist name match as above.

- [ ] **Step 1: Write the failing tests** (all names invented)

```python
W = wanted_for("Nova Rail, Kite Sun", "Nova Rail, Kite Sun", "Glass Hour (feat. Kite Sun)", "Glass Hour")
def c(**kw): return TrackCandidate(**{"title": "Glass Hour", "artists": ("Nova Rail",), "albums": ("Glass Hour",),
                                     "length_sec": 201, "score": 100, "full_credits": False, **kw})

def test_feat_part_and_punctuation_are_ignored(): assert accepts(W, c(title="Glass Hour!"))
def test_extended_mix_is_a_different_title(): assert not accepts(W, c(title="Glass Hour (Extended Mix)"))
def test_unrelated_top_hit_is_rejected(): assert not accepts(W, c(title="Paper Crown", artists=("Big Star Name",)))
def test_same_named_artist_on_other_album_is_rejected(): assert not accepts(W, c(albums=("Club Night Mix 2011",)))
def test_deluxe_edition_counts_as_same_album(): assert accepts(W, c(albums=("Glass Hour (Deluxe Edition)",)))
def test_length_outside_bounds_is_rejected():
    assert not accepts(W, c(length_sec=12)); assert not accepts(W, c(length_sec=None))
def test_no_album_multi_artist_needs_full_credits():
    w = wanted_for("Nova Rail, Kite Sun", "Nova Rail, Kite Sun", "Glass Hour", None)
    assert not accepts(w, c(albums=(), full_credits=False))
    assert not accepts(w, c(albums=(), full_credits=True))
    assert accepts(w, c(albums=(), artists=("Nova Rail", "Kite Sun"), full_credits=True))
def test_accents_and_scandinavian_letters_fold():
    w = wanted_for("Øland", "Øland", "Café", None)
    assert accepts(w, c(title="Cafe", artists=("Oland",), albums=()))
def test_pick_length_takes_most_common_among_accepted():
    assert pick_length(W, [c(length_sec=201, score=90), c(length_sec=200, score=99), c(length_sec=201, score=80)]) == 201
def test_pick_length_only_looks_at_five_best(): ...  # six candidates, the only accepted one has the lowest score -> None
```

- [ ] **Step 2: Run, expect FAIL** (`ModuleNotFoundError`). Run: `uv run pytest tests/enrich/test_matching.py -v`

- [ ] **Step 3: Implement `enrich/matching.py`**

- [ ] **Step 4: Run, expect PASS**

- [ ] **Step 5: Commit** `feat(enrich): add strict track and album match rules`

---

### Task 3: MusicBrainz client

**Files:**
- Modify: `backend/src/tidalwave/musicbrainz/client.py`
- Test: `backend/tests/musicbrainz/test_client.py`

**Interfaces:**
- Consumes: `TrackCandidate` (Task 2).
- Produces (methods on `MusicBrainzClient`):

```python
async def search_recordings(self, artist: str, title: str) -> list[TrackCandidate]
async def search_release_groups(self, artist: str, album: str) -> list[ReleaseGroupHit]
async def artist_genres(self, name: str) -> list[tuple[str, int]] | None   # None: no exact artist match
@dataclass(frozen=True, slots=True)
class ReleaseGroupHit:
    id: str
    title: str
    artists: tuple[str, ...]
    release_id: str | None       # first release of the group, for album_art.mbid
```

- `_get(path, params)` no longer adds `inc=release-groups`. `release_year` and `track_release_year` pass it themselves. Requests follow redirects (`follow_redirects=True` on the call).
- Search uses `/recording`, `/release-group` and `/artist` with `query=`, `limit=5`. Field values are quoted with Lucene special characters escaped (`+ - && || ! ( ) { } [ ] ^ " ~ * ? : \ /`). Recording query: `recording:"<title_without_feat>" AND artist:"<first artist>"`. Candidate `albums` come from `releases[].title`, `artists` from `artist-credit[].name`, `full_credits=True`, `length_sec = length // 1000`.
- `artist_genres`: search `/artist?query=artist:"<name>"`. Take the highest-score hit whose `name_key` equals ours, else None. Then `artist/<id>?inc=genres+tags`. Use `genres`, or `tags` when genres is empty. Scale counts as `round(100 * count / max_count)`. Returns `[]` when the artist has neither. That is two requests.

- [ ] **Step 1: Write failing tests** with respx:
  - `test_requests_follow_redirects`: `release/OLD` answers 301 to `release/NEW`, which answers JSON. `release_year("OLD")` returns the year.
  - `test_release_year_still_sends_release_groups_inc`: the existing assertion on params stays green.
  - `test_search_recordings_maps_candidates_and_escapes_query`: title `Glass Hour (feat. Kite Sun)`, artist `Nova Rail, Kite Sun`. The query param equals `recording:"Glass Hour" AND artist:"Nova Rail"`. The response maps to one `TrackCandidate` with albums, artists, length and score.
  - `test_artist_genres_scales_counts`: genres `[("hardstyle", 4), ("edm", 2), ("rawstyle", 1)]` come back as `[("hardstyle", 100), ("edm", 50), ("rawstyle", 25)]`.
  - `test_artist_genres_none_without_exact_name`
  - `test_search_503_raises_rate_limited`

- [ ] **Step 2: Run, expect FAIL**. Run: `uv run pytest tests/musicbrainz/test_client.py -v`
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS** (whole file, including the old tests)
- [ ] **Step 5: Commit** `fix(musicbrainz): follow redirects for merged ids` (redirect fix and its test), then `feat(musicbrainz): add recording, release group and artist search`

---

### Task 4: Deezer client

**Files:**
- Create: `backend/src/tidalwave/deezer/__init__.py`, `backend/src/tidalwave/deezer/client.py`
- Test: `backend/tests/deezer/test_client.py`

**Interfaces:**
- Produces:

```python
class DeezerRateLimited(Exception): ...
@dataclass(frozen=True, slots=True)
class AlbumHit:
    title: str
    artist: str
    cover_url: str | None        # cover_medium
class DeezerClient:
    def __init__(self, http: httpx.AsyncClient, *, base_url: str = "https://api.deezer.com", min_interval: float = 0.11) -> None
    async def search_tracks(self, artist: str, title: str) -> list[TrackCandidate]   # full_credits=False, albums=(album.title,), artists=(artist.name,), score = 100 - index
    async def search_albums(self, artist: str, album: str) -> list[AlbumHit]
```

- Queries: `q=artist:"<first artist>" track:"<title without feat>"`, `limit=5`. Albums: `q=artist:"<first artist>" album:"<album>"`.
- JSON `error.code == 4` raises `DeezerRateLimited`. Any other `error` returns `[]`.

- [ ] **Step 1: Failing tests**: `test_search_tracks_maps_candidates`, `test_quota_error_raises_rate_limited`, `test_other_error_returns_empty`, `test_search_albums_maps_cover`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**
- [ ] **Step 5: Commit** `feat(deezer): add minimal track and album search client`

---

### Task 5: Last.fm "unavailable"

**Files:**
- Modify: `backend/src/tidalwave/lastfm/client.py`, `backend/src/tidalwave/ingest/poller.py`, `backend/src/tidalwave/routes/auth.py` (`sync_now`), `backend/src/tidalwave/main.py`
- Create: `backend/src/tidalwave/lastfm/availability.py`
- Test: `backend/tests/ingest/test_poller.py`, `backend/tests/routes/test_auth_routes.py`, `backend/tests/lastfm/test_availability.py`

**Interfaces:**
- Produces:
  - `PRO_REQUIRED = 33` in `lastfm/client.py`, and `LastfmError.unavailable` property (`code == PRO_REQUIRED`).
  - `class LastfmAvailability` with `SKIP_SECONDS = 3600.0`, `available(self) -> bool`, `mark_unavailable(self) -> None`. It uses `time.monotonic` through a module-level `_clock()` so tests can monkeypatch it. It is instantiated as `app.state.lastfm_availability` in `create_app`.
  - `ingest_one_user` returns `"unavailable"` on error 33 and logs one warning line without a traceback. The user stays connected.
  - `POST /auth/sync`: when `app.state.lastfm_availability.available()` is False, it answers the `_me_payload` with `added: 0, sync_status: "unavailable"` and makes no Last.fm call. When the ingest returns `"unavailable"`, it calls `mark_unavailable()`.

- [ ] **Step 1: Failing tests**
  - `test_poll_reports_unavailable_without_disconnecting`: two users. The fake client raises `LastfmError(33, "Pro Required")` for the first and returns a page for the second. Report is `{"a": "unavailable", "b": 1}`, and `a.disconnected is False`.
  - `test_sync_reports_unavailable_and_skips_lastfm_afterwards`: the first sync with a 33 fake gives `sync_status == "unavailable"`. A second sync after the 60-second cooldown (monkeypatch `time.monotonic` in routes.auth) makes no fake call.
  - `test_availability_recovers_after_an_hour`: patch `_clock`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**: `uv run pytest tests/ingest/test_poller.py tests/routes/test_auth_routes.py tests/lastfm -v`
- [ ] **Step 5: Commit** `fix(lastfm): treat error 33 as unavailable instead of failing`

---

### Task 6: Length lookups as a source chain

**Files:**
- Create: `backend/src/tidalwave/enrich/sources.py`
- Modify: `backend/src/tidalwave/ingest/durations.py` (rewrite of `fill_missing_durations`, `_resolve_one` removed)
- Test: `backend/tests/ingest/test_durations.py` (rewrite), `backend/tests/enrich/test_sources.py`

**Interfaces:**
- Consumes: Tasks 2–5.
- Produces in `enrich/sources.py`:

```python
class LookupUnavailable(Exception): """This source cannot answer for the rest of the run."""

class LengthSource(Protocol):
    name: str
    async def track_length(self, wanted: Wanted) -> int | None: ...   # None: source has no length (recorded as asked)

class LastfmLengths:      name = "lastfm";      def __init__(self, client: LastfmClient)            # get_track_info(wanted.artist, wanted.title); codes 29/33 -> LookupUnavailable; 6 -> None; other LastfmError/httpx error -> re-raise
class MusicBrainzLengths: name = "musicbrainz"; def __init__(self, client: MusicBrainzClient)       # pick_length(wanted, search_recordings(...)); MusicBrainzRateLimited -> LookupUnavailable
class DeezerLengths:      name = "deezer";      def __init__(self, client: DeezerClient)            # pick_length(wanted, search_tracks(...)); DeezerRateLimited -> LookupUnavailable
```

- In `ingest/durations.py`:

```python
async def fill_missing_durations(
    session: AsyncSession,
    sources: Sequence[LengthSource],
    *,
    budgets: Mapping[str, int] | None = None,   # per source name; missing key = no limit
    user_id: int | None = None,
) -> int   # listens updated
async def apply_known_durations(session: AsyncSession, *, user_id: int | None = None) -> int
```

- Behaviour:
  - For each source in order, select (canonical artist, track, `mode()` of album, `mode()` of artist_raw) among listens with `duration_sec IS NULL`. Skip any track whose `track_durations` row has a length, or lists the source in `sources_asked`. Order by listen count desc, then random. Limit by budget.
  - Per item: `wanted_for(...)`, then `await source.track_length(wanted)`. A number upserts the row with that length. `None` appends the source name to `sources_asked`, creating the row if needed. `LookupUnavailable` stops this source and moves to the next one. Any other exception is logged with `log.warning` (no traceback for `httpx.HTTPError`) and records nothing.
  - Between sources, and at the end, call `apply_known_durations`. It is one `UPDATE listens SET duration_sec = td.duration_sec FROM track_durations td WHERE …` statement for NULL listens.
- The existing `TrackInfoSource` protocol goes. Callers (cli) move to the chain in Task 9.

- [ ] **Step 1: Failing tests** with in-memory fake sources:
  - `test_first_source_wins_and_later_sources_skip_resolved_tracks`
  - `test_none_is_recorded_and_not_asked_again`
  - `test_unavailable_stops_only_that_source`: fake A raises `LookupUnavailable` on the first item, fake B still resolves.
  - `test_transient_error_records_nothing`
  - `test_existing_lastfm_unknown_row_is_eligible_for_musicbrainz`: row with `duration_sec=None, sources_asked=["lastfm"]`. A fake named "musicbrainz" is asked, one named "lastfm" is not.
  - `test_budget_limits_items_per_source`
  - `test_most_listened_track_first`
  - `test_user_scope_limits_selection`
  - `test_lastfm_adapter_maps_error_codes`, `test_musicbrainz_adapter_uses_pick_length` (in `test_sources.py`)
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**: `uv run pytest tests/ingest/test_durations.py tests/enrich -v`
- [ ] **Step 5: Commit** `feat(enrich): resolve track lengths from Last.fm, MusicBrainz and Deezer`

---

### Task 7: Cover lookups as a source chain

**Files:**
- Modify: `backend/src/tidalwave/enrich/sources.py`, `backend/src/tidalwave/ingest/covers.py`
- Test: `backend/tests/ingest/test_covers.py` (rewrite), `backend/tests/enrich/test_sources.py`

**Interfaces:**
- Produces:

```python
@dataclass(frozen=True, slots=True)
class CoverHit:
    image_url: str | None
    mbid: str | None = None
    track_count: int | None = None

class CoverSource(Protocol):
    name: str
    async def album_cover(self, artist: str, artist_raw: str | None, album: str) -> CoverHit | None: ...

class LastfmCovers:      name = "lastfm"       # get_album_info -> CoverHit; 29/33 -> LookupUnavailable
class MusicBrainzCovers: name = "musicbrainz"  # search_release_groups + accepts_album; then HEAD https://coverartarchive.org/release-group/<id>/front-250 (plain httpx, follow_redirects, no MB spacing): 2xx -> that URL, 404 -> image_url None; CoverHit(mbid=release_id)
class DeezerCovers:      name = "deezer"       # search_albums + accepts_album -> CoverHit(cover_url)

async def fill_missing_covers(session, sources: Sequence[CoverSource], *, budgets: Mapping[str, int] | None = None) -> int  # rows written or updated
```

- Eligible: albums with no `album_art` row, or with `image_url IS NULL` and the source not in `sources_asked`. A hit fills `image_url`, plus `mbid` and `track_count` when those are NULL; existing values are never overwritten. The source is appended to `sources_asked` either way.
- `MusicBrainzCovers` takes `MusicBrainzClient` and the shared `httpx.AsyncClient`. A MusicBrainz budget unit is one search request.

- [ ] **Step 1: Failing tests**: `test_cover_from_second_source_fills_missing_image`, `test_existing_mbid_is_kept`, `test_caa_404_means_no_cover_from_musicbrainz`, `test_release_mbid_stored_for_year_lookup`, `test_unavailable_stops_only_that_source`, `test_budget_limits_items_per_source`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**
- [ ] **Step 5: Commit** `feat(enrich): find album covers on MusicBrainz and Deezer`

---

### Task 8: Genre lookups as a source chain

**Files:**
- Modify: `backend/src/tidalwave/enrich/sources.py`, `backend/src/tidalwave/ingest/tags.py`
- Test: `backend/tests/ingest/test_tags.py`, `backend/tests/enrich/test_sources.py`

**Interfaces:**
- Produces:

```python
class GenreSource(Protocol):
    name: str
    async def artist_genres(self, artist: str) -> list[str] | None: ...   # already through pick_genres; None = unknown

class LastfmGenres:      name = "lastfm"       # get_artist_top_tags -> pick_genres; 29/33 -> LookupUnavailable
class MusicBrainzGenres: name = "musicbrainz"  # artist_genres(first artist of a comma-joined name) -> pick_genres(artist, scaled)

async def fill_missing_artist_tags(session, sources: Sequence[GenreSource], *, budgets: Mapping[str, int] | None = None) -> int
```

- Eligible: artists with no `artist_tags` row, or with `tags = '{}'` and the source not in `sources_asked`. A non-empty result replaces `tags`. The source is appended either way. A MusicBrainz budget unit is one request, so one artist costs two.

- [ ] **Step 1: Failing tests**: `test_empty_lastfm_tags_get_a_second_chance_on_musicbrainz`, `test_known_tags_are_not_overwritten`, `test_comma_joined_artist_is_looked_up_by_first_name`, `test_budget_counts_two_requests_per_artist`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**
- [ ] **Step 5: Commit** `feat(enrich): take artist genres from MusicBrainz when Last.fm has none`

---

### Task 9: Poll run, settings, CLI, Helm

**Files:**
- Modify: `backend/src/tidalwave/config.py`, `backend/src/tidalwave/cli.py`, `backend/pyproject.toml`, `helm/tidalwave/values.yaml`, `helm/tidalwave/templates/poller-cronjob.yaml`
- Test: `backend/tests/test_cli.py`, `backend/tests/test_config.py`

**Interfaces:**
- Produces:
  - `Settings.musicbrainz_budget` default `20`. `Settings.deezer_url: str = "https://api.deezer.com"`. `Settings.deezer_budget: int = Field(default=100, ge=0)`.
  - `cli._enrich(session, http, settings, *, unlimited: bool) -> dict[str, int]`. It builds the three chains (Last.fm adapters first, then MusicBrainz, then Deezer). With `unlimited=False`, budgets are `{"lastfm": _POLL_*_BUDGET, "musicbrainz": settings.musicbrainz_budget, "deezer": settings.deezer_budget}`; with `unlimited=True` there are none. A budget of 0 leaves the source out. It runs lengths, then covers, then genres, then years, and commits after each.
  - `_poll()` calls `poll_all_users`, commits, then `_enrich(..., unlimited=False)`.
  - New entry point `tidalwave-backfill-enrichment = "tidalwave.cli:backfill_enrichment"` runs `_enrich(..., unlimited=True)`.
  - Helm: `poller.musicbrainzBudget: 20` (rename of `releaseYearBudget`, keeping a fallback to the old key in the template), `poller.deezerBudget: 100`, `poller.deezerUrl: ""`, mapped to `TIDALWAVE_DEEZER_BUDGET` / `TIDALWAVE_DEEZER_URL`.

- [ ] **Step 1: Failing tests**: `test_poll_commits_ingest_before_enrichment`, `test_enrich_runs_lengths_covers_genres_years_in_order`, `test_zero_budget_leaves_source_out`, `test_backfill_enrichment_entry_point_exists`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**, plus `helm template helm/tidalwave | grep -A1 TIDALWAVE_DEEZER`
- [ ] **Step 5: Commit** `feat(poller): run the enrichment chain after each poll`

---

### Task 10: Scrobble tokens

**Files:**
- Create: `backend/src/tidalwave/scrobble/__init__.py`, `backend/src/tidalwave/scrobble/tokens.py`, `backend/src/tidalwave/routes/scrobble_tokens.py`
- Modify: `backend/src/tidalwave/main.py`
- Test: `backend/tests/scrobble/test_tokens.py`, `backend/tests/routes/test_scrobble_token_routes.py`

**Interfaces:**
- Produces:

```python
async def create_token(session: AsyncSession, user_id: int, label: str | None) -> tuple[ScrobbleToken, str]
async def list_tokens(session: AsyncSession, user_id: int) -> list[ScrobbleToken]   # newest first
async def delete_token(session: AsyncSession, user_id: int, token_id: int) -> bool
async def authenticate(session: AsyncSession, raw: str | None) -> tuple[User, ScrobbleToken] | None
def token_from_request(authorization: str | None, query_token: str | None) -> str | None   # "Token x" / "token x" / ?token=x
```

- Routes, router prefix `/auth/scrobble-tokens`, `current_user` required:
  - `GET ""` returns `[{"id", "label", "created_at", "last_used_at"}]`.
  - `POST ""` takes body `{"label": str | null}` (max 40 chars, stripped, empty becomes null) and returns `201` with `{"id", "label", "created_at", "last_used_at": null, "token"}`.
  - `DELETE "/{token_id}"` returns `204`, or `404` when the token is not the user's.
- Timestamps serialise in the user's timezone the way `_me_payload` does.

- [ ] **Step 1: Failing tests**: `test_create_returns_token_once_and_stores_hash` (the list never contains `token`; the DB holds `sha256`), `test_authenticate_rejects_unknown_and_empty`, `test_token_from_request_accepts_both_scheme_spellings_and_query`, `test_routes_require_login`, `test_cannot_delete_someone_elses_token`, `test_deleted_token_is_rejected_and_listens_stay`, `test_label_is_trimmed_and_limited`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**
- [ ] **Step 5: Commit** `feat(scrobble): add personal scrobble tokens`

---

### Task 11: Storing submitted listens

**Files:**
- Create: `backend/src/tidalwave/scrobble/submissions.py`, `backend/src/tidalwave/scrobble/dedup.py`
- Modify: `backend/src/tidalwave/ingest/service.py` (`_collect_and_store`)
- Test: `backend/tests/scrobble/test_submissions.py`, `backend/tests/scrobble/test_dedup.py`, `backend/tests/ingest/test_service.py`

**Interfaces:**
- Produces:

```python
class SubmissionError(ValueError): ...
@dataclass(frozen=True, slots=True)
class SubmittedListen:
    artist: str; track: str; album: str | None
    listened_at: datetime | None          # UTC; None only for playing_now
    duration_sec: int | None
    track_mbid: str | None; album_mbid: str | None; artist_mbid: str | None
@dataclass(frozen=True, slots=True)
class Submission:
    listen_type: Literal["single", "import", "playing_now"]
    listens: tuple[SubmittedListen, ...]

def parse_submission(body: object) -> Submission
async def store_listens(session: AsyncSession, user_id: int, token_id: int, listens: Sequence[SubmittedListen]) -> int

# scrobble/dedup.py
@dataclass(frozen=True, slots=True)
class PlayKey:
    artist_raw: str; artist: str; track: str; played_at: datetime
async def covered(
    session: AsyncSession, user_id: int, plays: Sequence[PlayKey], *,
    skip_token_id: int | None = None,         # existing listens from this token never cover
    only_source: str | None = None,           # restrict existing listens to this source
) -> set[int]                                 # indexes into plays
```

- `parse_submission` messages (exact strings, the API returns them as `error`):
  - `"Invalid JSON document submitted."` when the body is not an object
  - `"listen_type must be one of single, playing_now, import."`
  - `"payload must be a non-empty list."`
  - `"single and playing_now take exactly one listen."`
  - `"import takes at most 1000 listens."`
  - `"track_metadata.artist_name and track_metadata.track_name are required."`
  - `"listened_at is required for single and import."` and `"listened_at must be an integer timestamp."`
  - `"playing_now must not carry listened_at."`
- Length: `additional_info.duration_ms // 1000`, else `additional_info.duration`. Either is kept only in `[1, 10800]`. Mapping: `release_mbid` goes to `album_mbid`, `track_mbid` to `track_mbid`, `artist_mbids[0]` to `artist_mbid`. Empty strings become None.
- `store_listens`: apply `alias_map`, `album_alias_map`, `track_alias_map`. Run `covered(..., skip_token_id=token_id)`, which compares against existing listens within `DEDUP_WINDOW` using `track_key` and `spelling_key`; each existing listen covers at most one play, closest first. Insert the rest with `source="scrobble"` and `scrobble_token_id`, `ON CONFLICT DO NOTHING` on `uq_listen_dedup`. Upsert `track_durations` for submitted lengths: insert, or update when `duration_sec IS NULL`, never overwrite a known value. Set `token.last_used_at = now()`. Return the inserted count.
- `_collect_and_store` (Last.fm ingest) drops scrobbles that `covered(..., only_source="scrobble")` reports, before `upsert_listens`.

- [ ] **Step 1: Failing tests**
  - Parsing: one test per error message, `test_duration_ms_wins_over_duration`, `test_out_of_range_length_is_dropped`, `test_mbids_are_mapped`.
  - Storing: `test_single_listen_is_stored_as_scrobble`, `test_submission_uses_merge_aliases`, `test_retry_with_same_timestamp_is_dropped`, `test_same_play_from_other_token_is_dropped`, `test_repeat_play_through_same_token_is_kept`, `test_import_batch_with_two_plays_of_one_track_keeps_both`, `test_submitted_length_fills_unknown_cache_row_but_not_known_one`, `test_last_used_at_is_set`.
  - Last.fm side: `test_lastfm_scrobble_covered_by_direct_scrobble_is_skipped` (in `tests/ingest/test_service.py`).
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**: `uv run pytest tests/scrobble tests/ingest/test_service.py -v`
- [ ] **Step 5: Commit** `feat(scrobble): store listens submitted in ListenBrainz format`

---

### Task 12: ListenBrainz endpoints, now playing, CORS, routing

**Files:**
- Create: `backend/src/tidalwave/routes/listenbrainz.py`, `backend/src/tidalwave/scrobble/now_playing.py`
- Modify: `backend/src/tidalwave/stats/now_playing.py`, `backend/src/tidalwave/routes/stats.py` (`now_playing` route passes availability), `backend/src/tidalwave/main.py` (`SharedCors` → `ApiCors`, path fix), `helm/tidalwave/templates/ingress.yaml`, `frontend/vite.config.ts` (`API_PREFIXES` gains `/listenbrainz`)
- Test: `backend/tests/routes/test_listenbrainz_routes.py`, `backend/tests/routes/test_now_playing_routes.py`

**Interfaces:**
- Consumes: Tasks 10, 11, 5.
- Produces:

```python
# scrobble/now_playing.py
NOW_PLAYING_FALLBACK = timedelta(minutes=10)
async def set_playing(session, user_id: int, listen: SubmittedListen, *, now: datetime) -> None   # aliases applied
async def clear_if_playing(session, user_id: int, listens: Sequence[SubmittedListen]) -> None     # after single/import
async def current(session, user_id: int, *, now: datetime) -> NowPlaying | None                   # None if expired
# stats/now_playing.py
async def now_playing(cache: Cache, session, client, user_id: int, availability: LastfmAvailability) -> dict | None
```

- Routes (`APIRouter(prefix="/listenbrainz/1")`):
  - `GET /validate-token` returns the spec's bodies exactly: `{"code": 200, "message": "Token valid.", "valid": True, "user_name": user.lastfm_username}` or `{"code": 200, "message": "Token invalid.", "valid": False}`.
  - `POST /submit-listens` answers `401 {"code": 401, "error": "Invalid authorization token."}`, `400 {"code": 400, "error": <SubmissionError text>}` or `200 {"status": "ok"}`. `playing_now` calls `set_playing`; the others call `store_listens` and then `clear_if_playing`.
- `now_playing()` returns the stored row when present, as `{"track", "artist", "album", "image_url"}` with `image_url` from `album_art`. Otherwise it asks Last.fm only when `availability.available()`, and calls `mark_unavailable()` on error 33.
- `ApiCors`: `/shared/` keeps GET-only CORS. `/listenbrainz/` gets `allow_origins=["*"]`, `allow_methods=["GET", "POST", "OPTIONS"]`, `allow_headers=["Authorization", "Content-Type"]`, no credentials. Before routing, `scope["path"]` starting with `/listenbrainz//` collapses repeated slashes after the prefix.
- Ingress: `/listenbrainz` added to the backend path list.

- [ ] **Step 1: Failing tests**
  - `test_validate_token_valid_and_invalid`, `test_validate_token_accepts_lowercase_scheme`, `test_validate_token_accepts_query_parameter`
  - `test_submit_requires_token`, `test_submit_single_stores_listen`, `test_submit_import_batch`, `test_submit_rejects_bad_payload_with_message`, `test_disconnected_user_can_still_submit`
  - `test_playing_now_shows_in_now_playing_route`, `test_now_playing_uses_merge_aliases`, `test_single_clears_playing_now`, `test_playing_now_expires`
  - `test_now_playing_skips_lastfm_after_error_33`
  - `test_cors_preflight_on_listenbrainz_only` (OPTIONS with `Origin: https://desktop.tidal.com` and `Access-Control-Request-Headers: authorization,content-type` gets `access-control-allow-origin: *`; the same on `/stats/summary` gets no CORS header)
  - `test_doubled_slash_reaches_submit`
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**: `uv run pytest tests/routes -v`; `helm template helm/tidalwave | grep -B2 -A6 listenbrainz`
- [ ] **Step 5: Commit** `feat(scrobble): serve ListenBrainz submit and validate-token endpoints`

---

### Task 13: Stats: unknown lengths and live sources

**Files:**
- Modify: `backend/src/tidalwave/stats/queries.py` (`summary_stats`, `ListenSource`), `backend/src/tidalwave/imports/service.py` (`source_summary`)
- Test: `backend/tests/stats/test_queries.py`, `backend/tests/imports/test_service.py`

**Interfaces:**
- Produces:
  - `summary_stats` adds `"unknown_duration_listens": int` (`count(*) FILTER (WHERE duration_sec IS NULL)`). The previous-period payload carries it too.
  - `LIVE_SOURCES = ("lastfm", "scrobble")` in `imports/service.py`. `source_summary` treats both as live. Its keys stay the same, so the frontend contract does not change; `lastfm_first` means "first live listen" now.
  - `ListenSource` gains `"scrobble"`.

- [ ] **Step 1: Failing tests**: `test_summary_counts_listens_without_length`, `test_scrobble_listens_are_not_imported`.
- [ ] **Step 2: Run, expect FAIL**
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, expect PASS**, then the full backend suite: `uv run ruff check src tests && uv run mypy src && uv run pytest -q`
- [ ] **Step 5: Commit** `feat(stats): report listens without a known length`

---

### Task 14: Frontend

**Files:**
- Modify: `backend/openapi.json` (regenerated), `frontend/src/lib/api/schema.d.ts` (regenerated), `frontend/src/lib/api/client.ts`, `frontend/src/lib/format.ts`, `frontend/src/lib/components/UserMenu.svelte`, `frontend/src/lib/components/Dashboard.svelte` (time tile), the source label map (wherever `ListenSource` labels live: `grep -rn "apple_music" frontend/src/lib`)
- Create: `frontend/src/routes/(app)/scrobbling/+page.svelte`, `frontend/src/lib/components/ScrobblingPage.svelte`
- Test: `frontend/src/lib/components/ScrobblingPage.test.ts`, `frontend/src/lib/format.test.ts`, `frontend/src/lib/components/UserMenu.test.ts`, `frontend/src/lib/components/Dashboard.test.ts`

**Interfaces:**
- Produces in `client.ts`:

```ts
export interface ScrobbleToken { id: number; label: string | null; created_at: string; last_used_at: string | null; }
export interface NewScrobbleToken extends ScrobbleToken { token: string; }
// Summary gains: unknown_duration_listens: number;
// ListenSource gains 'scrobble'
// api.scrobbleTokens(): Promise<ScrobbleToken[]>
// api.createScrobbleToken(label: string | null): Promise<NewScrobbleToken>
// api.deleteScrobbleToken(id: number): Promise<void>
// sync result sync_status gains 'unavailable'
```

- `durationStat(listens, seconds, unknown = 0)` keeps its current result when `seconds === 0 && listens > 0`. Otherwise, when `unknown > 0`, it adds `sub: "<formatCount(unknown)> without a known length"`.
- Scrobbling page (copy is fixed):
  - Heading `Scrobbling`. Intro: `Send your plays straight to tidalwave. Last.fm no longer lets apps read listening history without a paid plan.`
  - Two URL rows: `Pano Scrobbler (Android)` with `${location.origin}/listenbrainz/` and `TidaLuna (Tidal desktop)` with `${location.origin}/listenbrainz`. Each has a `Copy` button.
  - Steps. TidaLuna: `Plugin store → ListenBrainz → set the domain above and paste a token.` Pano: `Settings → Accounts → Custom ListenBrainz → set the API root above and paste a token.`
  - Token list (label or `Unnamed`, `Created …`, `Last used …` or `Never used`, `Revoke`). Form: label input with placeholder `PC, Phone…` and button `Create token`.
  - After creating: the token in a monospace box, a `Copy` button and the line `This token is shown once. Store it in your scrobbler now.`
- User menu: link `Scrobbling` next to `Spellings`. When `sync_status === "unavailable"`, the sync note reads `Last.fm no longer lets tidalwave read your listens. Set up scrobbling instead.` with a link to `/scrobbling`.
- Regenerate the API types: `uv run --no-sync python -c "from tidalwave.main import app; import json; json.dump(app.openapi(), open('openapi.json','w'))"` in `backend/`, then `pnpm gen:api`.

- [ ] **Step 1: Failing tests**: `ScrobblingPage` lists tokens, creates one and shows it once (the list refresh does not show it), revokes, shows both URLs from `location.origin`; `durationStat` unknown sub-line; `UserMenu` link and unavailable note; `Dashboard` passes `unknown_duration_listens`.
- [ ] **Step 2: Run, expect FAIL**: `pnpm test`
- [ ] **Step 3: Implement**, following `SpellingsPage`/`ShareManager` structure and the glass-card styling
- [ ] **Step 4: Run, expect PASS**: `pnpm check && pnpm test`, plus a clean `git diff --exit-code src/lib/api/schema.d.ts` after a second regeneration
- [ ] **Step 5: Commit** `feat(frontend): add scrobbling page and unknown-length hint`

---

### Task 15: Verification and PR

**Files:** none committed beyond docs touch-ups.

- [ ] **Step 1: Local end-to-end with real payload shapes.** Run the backend against the local DB (`uv run alembic upgrade head`, then `uv run uvicorn tidalwave.main:app --port 8080`) with a seeded user and token. POST the exact bodies TidaLuna and Pano build:
  - TidaLuna: `single`, `additional_info.duration` in seconds, `Token` header, path `/listenbrainz/1/submit-listens`.
  - Pano: `import` with two listens, `duration_ms`, `token` header, root with trailing slash, plus `playing_now?return_msid=true`.
  - Then a preflight `OPTIONS`.
  Expected: `{"status":"ok"}`, rows with lengths, now playing set, preflight headers present.
- [ ] **Step 2: Real-data recovery rate**, run locally and not committed. Draw 50 random (artist, artist_raw, track, album) of production listens without a length, read-only: `kubectl -n tidalwave exec tidalwave-cluster-2 -c postgres -- psql -U postgres -d tidalwave -At -F $'\t' -c "set default_transaction_read_only=on; …"` into `~/.cache/scratch/tw-eval/sample.tsv`. Run the MusicBrainz and Deezer length sources over it with real clients. Record accepted counts per source and combined, and spot-check ten accepted ones by hand.
  Expected: a combined rate; report it in the PR as numbers only. If spot checks find a wrong length, tighten `accepts` with a new invented-name test first.
- [ ] **Step 3: Full checks**: backend `ruff`, `mypy`, `pytest`; frontend `pnpm check`, `pnpm test`, `pnpm build`.
- [ ] **Step 4: Push and open the PR** against `master`. Title: `feat: direct scrobbling and Last.fm-free enrichment`. The body has what changed, how to set up the clients, the recovery rate, and the post-deploy checks (a TidaLuna play appears with a length; now playing; one poll run logs no traceback and resolves lengths from MusicBrainz and Deezer; `tidalwave-backfill-enrichment` for the backlog). No merge without the owner's word.
