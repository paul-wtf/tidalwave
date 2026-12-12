# Sign in with Tidal, Last.fm removed: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** tidalwave signs people in with Tidal (OAuth 2.1 + PKCE) and contains no Last.fm code, config or wording beyond the historical `lastfm` listen source.

**Architecture:** A small Tidal OAuth client reads the identity once per sign-in. Profiles are keyed by `users.tidal_user_id`; the public name is `users.username`. Pending sign-in state travels in signed, time-limited cookies. The Last.fm ingest, lookups and now playing go away; the poller CronJob becomes an enrichment-only job.

**Tech Stack:** FastAPI, SQLAlchemy async, Alembic, httpx, itsdangerous, respx, pytest-asyncio; SvelteKit/Svelte 5, vitest, Playwright; Helm.

**Spec:** `docs/superpowers/specs/2026-12-12-tidal-login-design.md`

## Global Constraints

- Everything in git is English. No code comments unless the code next to them cannot explain them.
- Conventional Commits (`feat(auth): …`, `refactor(…)`, `chore(helm): …`, `docs: …`), body wrapped at 72, no attribution lines of any kind.
- A Claude Code editor session is attached: change files only with Edit/Write, never with sed, heredocs or scripts.
- Backend tests: `backend/.venv/bin/pytest` against the local Postgres in `~/.cache/scratch/tw-pg` (start it as in the session notes; stop and delete it at the end). Frontend: `pnpm test`, `pnpm check` in `frontend/`.
- Scratch files go to `~/.cache/scratch/<topic>`, not `/tmp`.
- Tidal endpoints: authorize `https://login.tidal.com/authorize`, token `https://auth.tidal.com/v1/oauth2/token`, identity `GET https://openapi.tidal.com/v2/users/me` with `Accept: application/vnd.api+json`, scope `user.read`, redirect `<public_base_url>/auth/tidal/callback`.
- Name rule: `^[A-Za-z0-9_.-]{2,30}$`, unique case-insensitively.
- Cookie lifetimes: PKCE flow cookie 600 s, pending-registration cookie 1800 s.
- The public repo must not contain personal data (real Tidal ids, emails, usernames of the operator).

## Review Focus

1. A Tidal id already on a profile with data must never be moved by attach or `tidalwave-link-tidal`; only an empty profile (no listens, scrobble tokens, shares, imports) gives it up, and it is deleted in the same transaction.
2. A tampered, expired or missing flow/pending cookie, or a `state` mismatch, ends on `/?login_error=…`, never a 500.
3. Allowlist mode with `emailVerified: false`, or an email only differing in case, must behave as specified (unverified never matches, case is ignored).
4. Renaming to a name that differs only in case from another profile is refused; renaming to one's own name in another case is allowed.
5. The migration must run on a database holding real Last.fm-era data (users with session keys, allowlist rows, sync_state rows) and downgrade cleanly.

---

### Task 1: Tidal OAuth client and settings

**Files:**
- Create: `backend/src/tidalwave/tidal/__init__.py`, `backend/src/tidalwave/tidal/client.py`
- Modify: `backend/src/tidalwave/config.py`
- Test: `backend/tests/tidal/__init__.py`, `backend/tests/tidal/test_client.py`, `backend/tests/test_config.py`

**Interfaces:**
- Produces:
  - `Settings.tidal_client_id: str = ""`, `Settings.tidal_client_secret: str = ""`, `Settings.tidal_auth_url = "https://login.tidal.com/authorize"`, `Settings.tidal_token_url = "https://auth.tidal.com/v1/oauth2/token"`, `Settings.tidal_api_url = "https://openapi.tidal.com/v2"`.
  - `tidal.client.new_pkce() -> tuple[str, str]` (verifier, S256 challenge, both URL-safe without padding).
  - `@dataclass(frozen=True) TidalIdentity(id: str, email: str | None, email_verified: bool, first_name: str | None)`.
  - `class TidalAuthError(Exception)`.
  - `class TidalAuth(http, *, client_id, client_secret, auth_url, token_url, api_url)` with `authorize_url(*, redirect_uri: str, state: str, challenge: str) -> str`, `async exchange(*, code: str, verifier: str, redirect_uri: str) -> str` (access token), `async identity(token: str) -> TidalIdentity`. Non-2xx or missing fields raise `TidalAuthError`.

- [ ] **Step 1: Write the failing tests**
  - `test_new_pkce_challenge_is_the_s256_of_the_verifier`: `base64url(sha256(verifier))` without `=` equals challenge; verifier length 43 to 128.
  - `test_authorize_url_carries_pkce_state_and_scope`: parsed query equals `{"response_type": "code", "client_id": "cid", "redirect_uri": "https://tw.test/auth/tidal/callback", "scope": "user.read", "code_challenge_method": "S256", "code_challenge": "ch", "state": "st"}`.
  - `test_exchange_posts_the_code_with_verifier_and_secret` (respx): form body has `grant_type=authorization_code`, `client_id`, `client_secret`, `code`, `redirect_uri`, `code_verifier`; returns `access_token`.
  - `test_exchange_failure_raises` for a 400 and for a 200 without `access_token`.
  - `test_identity_reads_users_me`: JSON:API body `{"data": {"id": "42", "attributes": {"email": "a@b.test", "emailVerified": true, "firstName": "Ada"}}}` → `TidalIdentity("42", "a@b.test", True, "Ada")`; request has `Authorization: Bearer tok` and the JSON:API accept header.
  - `test_identity_failure_raises` for 401 and for a body without `data.id`.
  - `test_config.py`: `tidal_client_id`/`tidal_client_secret` read from `TIDALWAVE_TIDAL_CLIENT_ID`/`TIDALWAVE_TIDAL_CLIENT_SECRET`.
- [ ] **Step 2: Run** `backend/.venv/bin/pytest tests/tidal tests/test_config.py -q`. Expected: FAIL (module missing).
- [ ] **Step 3: Implement** `tidal/client.py` and the settings.
- [ ] **Step 4: Run** the same command. Expected: PASS. Then ruff and mypy on `src`.
- [ ] **Step 5: Commit** `feat(tidal): OAuth client for signing in with Tidal`.

### Task 2: Remove the Last.fm ingest, lookups and now playing

Everything Last.fm does except sign-in goes; sign-in follows in Task 3. The user model is untouched here.

**Files:**
- Delete: `backend/src/tidalwave/ingest/poller.py`, `ingest/service.py`, the sync-state functions of `ingest/repository.py` (`get_sync_state`, the two upserts), `lastfm/availability.py`; tests `tests/ingest/test_poller.py`, `test_backfill.py`, `test_ingest_now.py`, `test_service.py`, `tests/lastfm/test_availability.py`, `test_client_recent.py`, `test_client_tags.py`.
- Modify: `enrich/sources.py` (drop `LastfmLengths`, `LastfmCovers`, `LastfmGenres`, `_ask_lastfm`, `lastfm_unavailable`, `LASTFM_PAUSE`, `LastfmError` handling in `ask_each`), `cli.py` (drop `poll`, `backfill`, `_POLL_LASTFM_BUDGET`, the `lastfm` parameter of `_enrich`; add `enrich()` = limited run of all kinds), `pyproject.toml` scripts (`tidalwave-enrich = "tidalwave.cli:enrich"`, drop `tidalwave-poll`, `tidalwave-backfill`), `stats/now_playing.py` (stored scrobbler state only), `routes/stats.py` (now playing route without Last.fm client), `routes/auth.py` (drop `POST /auth/sync`, `last_synced_at`/`last_played_at` from `/auth/me`), `routes/admin.py` (drop `SyncState` join and `last_synced_at`), `main.py`/`deps.py` (drop availability and `get_lastfm_client` users other than the login routes), `lastfm/client.py` (keep only `get_session` and signing for the old login until Task 3), `imports/service.py` (rename `imported_before_lastfm`→`imported_before_live`, `lastfm_first`→`first_live`), `stats/album_runs.py` comment, `ingest/years.py` docstring.
- Test: `tests/enrich/test_sources.py`, `tests/test_cli.py`, `tests/routes/test_now_playing_routes.py`, `tests/routes/test_auth_routes.py`, `tests/routes/test_admin_routes.py`, `tests/imports/test_service.py`, `tests/ingest/test_durations.py`, `test_covers.py`, `test_tags.py`.

**Interfaces:**
- Produces: `cli.enrich() -> None` (entry point `tidalwave-enrich`); `_enrich(session, http, settings, *, limited, kinds=_ALL_KINDS, user_id=None)`; `stats.now_playing.now_playing(session, user_id) -> dict | None`; import summary keys `imported_before_live`, `first_live`.
- Consumes: nothing new.

- [ ] **Step 1: Adjust tests first**: delete the Last.fm-only tests listed above; rewrite tests that built Last.fm sources to use the MusicBrainz/Deezer fakes; `test_cli.py` asserts `enrich` runs `_enrich(limited=True)` with MusicBrainz and Deezer only; now playing route tests cover stored state and `null` without any Last.fm call; auth/admin route tests assert the dropped fields are gone and `POST /auth/sync` is 404/405; import summary tests use the new key names.
- [ ] **Step 2: Run** `backend/.venv/bin/pytest -q`. Expected: FAIL in the adjusted tests.
- [ ] **Step 3: Implement** the removals and renames.
- [ ] **Step 4: Run** the full suite, ruff, mypy. Expected: PASS. `grep -rni "lastfm\|last\.fm" backend/src` lists only `lastfm/client.py`, `lastfm/signing.py`, `routes/auth.py` login/callback, `deps.get_lastfm_client`, config keys, models, `auth/service.py`, the `lastfm` source literal and historical docstrings.
- [ ] **Step 5: Commit** `refactor: drop the Last.fm ingest, lookups and now playing`, body naming the new `tidalwave-enrich` command.

### Task 3: Profiles, registration by email, and the migration

**Files:**
- Create: `backend/migrations/versions/<rev>_tidal_profiles.py` (down_revision = current head), `backend/src/tidalwave/auth/profiles.py`, `backend/tests/seed.py`, `backend/tests/test_migration_tidal_profiles.py`, `backend/tests/auth/test_profiles.py`
- Modify: `models/db.py` (`User.username`, `User.tidal_user_id` unique nullable `String(64)`, drop `lastfm_session_key`, `disconnected`; `AllowlistEntry.email` with lower-unique index `uq_allowlist_entry_email`; delete `SyncState`), `auth/registration.py`, `auth/allowlist.py`, `auth/service.py` (only `delete_account` remains), `config.py` (allowlist validator), every `lastfm_username` reader (`routes/admin.py`, `routes/compare.py`, `routes/share_page.py`, `routes/listenbrainz.py`, `routes/auth.py` export name, `reports/weekly.py`), `routes/admin.py` allowlist body (`email`), delete `lastfm/` package, `deps.get_lastfm_client`, the Last.fm login/callback routes and `lastfm` settings; all tests that call `upsert_user_from_session` or `ingest.repository.upsert_listens`.

**Interfaces:**
- Produces:
  - `auth.profiles`: `NAME = re.compile(r"[A-Za-z0-9_.-]{2,30}")`; `valid_name(name: str) -> bool`; `suggest_name(first_name: str | None) -> str` (allowed characters only, padded/cut to the rule, fallback `"listener"`); `class NameTaken(Exception)`; `class TidalIdInUse(Exception)`; `async create_profile(session, *, username: str, tidal_user_id: str | None) -> User` (first profile becomes admin; raises `NameTaken`); `async profile_for_tidal_id(session, tidal_user_id) -> User | None`; `async rename(session, user, name) -> None` (raises `NameTaken`, `ValueError` for invalid); `async is_empty(session, user_id) -> bool` (no listens, scrobble tokens, shares, import jobs); `async attach_tidal(session, user, tidal_user_id) -> None` (no-op if already this user's; moves it off an empty other profile and deletes that profile; raises `TidalIdInUse` otherwise).
  - `auth.registration.ensure_allowed(email: str | None, email_verified: bool, *, mode: str, allowlist: list[str]) -> None` (raises `RegistrationDenied`).
  - `auth.allowlist`: entries keyed by `email`; `Entry(email, fixed, added_at, ignored: bool = False)`; `entries(session, env)` lists env values that are not email addresses with `ignored=True`; `runtime_emails(session) -> list[str]`.
  - `config.valid_email(value: str) -> bool`; `Settings.registration_allowlist` keeps only valid emails and logs `"ignoring allowlist entry %r: not an email address"` once per dropped value at startup; `Settings.ignored_allowlist: list[str]` holds them for the admin page.
  - Test helper `tests/seed.py`: `async add_user(session, username, *, tidal_user_id=None) -> User` (wraps `create_profile`), and `upsert_listens(session, user_id, scrobbles)` plus `Scrobble`, moved from `ingest/repository.py` and `models/domain.py` (delete both from `src` if nothing there uses them any more).
- Migration: rename `users.lastfm_username`→`username`; add `tidal_user_id` + unique constraint `uq_users_tidal_user_id`; drop `lastfm_session_key`, `disconnected`; `DELETE FROM allowlist_entries`; rename column `lastfm_username`→`email`, recreate the lower-unique index under the new name; drop table `sync_state`. Downgrade reverses it (`lastfm_session_key` re-added `NOT NULL DEFAULT ''`, `disconnected` default false, `sync_state` recreated empty).

- [ ] **Step 1: Write the failing tests**
  - `test_profiles.py`: `valid_name` accepts `"ab"`, `"a.b-c_d"`, 30 chars; rejects `"a"`, 31 chars, `"a b"`, `"ä"`. `suggest_name("Ada Lovelace") == "Ada_Lovelace"` (spaces to `_`), `suggest_name("Zoë") == "Zo"`, `suggest_name(None) == "listener"`, `suggest_name("X") == "X_"` (pad with `_` up to 2 characters), `suggest_name("A" * 40) == "A" * 30` (cut at 30). `create_profile` makes the first profile admin and the second not; `NameTaken` for `"ALICE"` when `"alice"` exists. `rename` to own name in other case passes, to another's in other case raises. `attach_tidal`: moves the id off an empty profile and deletes it; raises `TidalIdInUse` when the other profile has one listen, one token, one share or one import job (four cases).
  - `tests/auth/test_registration.py` rewritten: open mode always passes; allowlist matches case-insensitively; unverified never matches; `None` email never matches.
  - `test_config.py`: `TIDALWAVE_REGISTRATION_ALLOWLIST="a@b.test,lastfmname"` → `registration_allowlist == ["a@b.test"]`, `ignored_allowlist == ["lastfmname"]`, one warning logged.
  - `test_migration_tidal_profiles.py` (pattern of `test_migration_direct_scrobbling.py`): seed at the previous head a user with session key, an allowlist row and a sync_state row; upgrade; user keeps the name under `username` with `tidal_user_id` NULL; allowlist empty; `sync_state` gone; downgrade succeeds.
  - Admin route tests: allowlist POST takes `{"email": …}`, 422 for a non-email; GET lists ignored env entries with `ignored: true`; users list has `username`, `tidal_linked`, no `disconnected`.
- [ ] **Step 2: Run** `backend/.venv/bin/pytest tests/auth tests/test_config.py tests/test_migration_tidal_profiles.py tests/routes/test_admin_routes.py -q`. Expected: FAIL.
- [ ] **Step 3: Convert every test** that calls `upsert_user_from_session(db_session, "<name>", <key>, mode="open", allowlist=[])` to `add_user(db_session, "<name>")` and every `from tidalwave.ingest.repository import upsert_listens` / `models.domain import Scrobble` to `from seed import …`. 42 files, about 210 calls; this may be handed to a Sonnet subagent with the editor rule and the exact replacement patterns.
- [ ] **Step 4: Implement** models, migration, profiles, registration, allowlist, config, the readers, and delete the Last.fm package and login routes.
- [ ] **Step 5: Run** the full suite, ruff, mypy. Expected: PASS. `grep -rni "lastfm" backend/src` lists only the `lastfm` source literal, `server_default` of `listens.source`, and old migrations.
- [ ] **Step 6: Commit** `feat(auth): profiles keyed by Tidal id, allowlist by email`, body describing the migration and the dropped allowlist rows.

### Task 4: Tidal sign-in routes, attaching, renaming, admin command

**Files:**
- Create: `backend/src/tidalwave/auth/flow.py`, `backend/tests/routes/test_tidal_login_routes.py`
- Modify: `routes/auth.py`, `deps.py` (`get_tidal_auth`), `cli.py` (`link_tidal`), `pyproject.toml` (`tidalwave-link-tidal`), `routes/listenbrainz.py` (`user_name` = `username`), `backend/openapi.json`.
- Test: `tests/test_cli.py`, `tests/routes/test_auth_routes.py`, `tests/routes/test_listenbrainz_routes.py`

**Interfaces:**
- Consumes: Task 1 `TidalAuth`, `new_pkce`; Task 3 `auth.profiles.*`, `ensure_allowed`.
- Produces:
  - `auth.flow`: `FLOW_COOKIE = "tw_tidal_flow"`, `PENDING_COOKIE = "tw_pending"`; `FlowCodec(secret)` on `URLSafeTimedSerializer` with salts `tidalwave-flow`/`tidalwave-pending`: `encode_flow(state, verifier, intent: Literal["signin", "attach"]) -> str`, `decode_flow(token) -> dict | None` (max_age 600), `encode_pending(tidal_user_id, first_name) -> str`, `decode_pending(token) -> dict | None` (max_age 1800).
  - Routes:
    - `GET /auth/login?intent=signin|attach` → 307 to Tidal, sets flow cookie (httponly, samesite lax, secure when base URL is https). `attach` requires a session (401 otherwise).
    - `GET /auth/tidal/callback?code&state` or `?error` → on failure 307 to `/?login_error=<code>` with codes `denied` (error param), `expired` (no/invalid flow cookie or state mismatch), `tidal` (`TidalAuthError`), `not_allowed` (adds `&tidal_id=<id>`), `in_use` (attach refused). Clears the flow cookie in every case.
      - signin + known id → session cookie, 307 `/`.
      - signin + unknown id + allowed → pending cookie, 307 `/`.
      - attach → `attach_tidal(current user, id)`, 307 `/`.
    - `GET /auth/pending` → `{"suggested_name": str, "tidal_user_id": str}` or 404.
    - `POST /auth/register {"username"}` → 201 Me payload, sets session cookie, clears pending; 404 without pending; 409 `NameTaken`; 422 invalid name.
    - `PATCH /auth/me/username {"username"}` → Me payload; 409/422 as above.
    - `/auth/me` payload: `username`, `is_admin`, `timezone`, `tidal_user_id` (str | None), `weekly_report_webhook`.
  - `cli.link_tidal()` → `tidalwave-link-tidal <username> <tidal-user-id>`: uses `attach_tidal`; prints the outcome; exit code 1 on unknown name or `TidalIdInUse`.

- [ ] **Step 1: Write the failing tests** (`api` fixture, Tidal mocked with respx): each callback branch above, including tampered flow cookie, expired flow cookie (freeze time past 600 s), state mismatch, `error=access_denied`, token 400, allowlist with unverified email → `not_allowed&tidal_id=`, attach onto an empty other profile, attach refused (`in_use`), attach without session → 401; `/auth/pending` 404 without cookie; register happy path sets session and the next `/auth/me` works; register 409 on case-insensitive clash; rename 409/422/200; `validate-token` returns `user_name` = username; CLI `link_tidal` success and both failures.
- [ ] **Step 2: Run** `backend/.venv/bin/pytest tests/routes/test_tidal_login_routes.py tests/test_cli.py -q`. Expected: FAIL.
- [ ] **Step 3: Implement** `auth/flow.py`, the routes, `get_tidal_auth`, the CLI.
- [ ] **Step 4: Run** full suite, ruff, mypy. Expected: PASS. Regenerate `backend/openapi.json` with `.venv/bin/python -c "from tidalwave.main import app; import json; json.dump(app.openapi(), open('openapi.json','w'), indent=2)"` (match the existing file's formatting).
- [ ] **Step 5: Commit** `feat(auth): sign in with Tidal`.

### Task 5: Frontend

**Files:**
- Create: `frontend/src/lib/components/ChooseName.svelte` (+ test), `frontend/src/lib/components/ConnectTidalBanner.svelte` (+ test)
- Delete: `ReconnectBanner.svelte` (+ test)
- Modify: `lib/api/client.ts` (Me, AdminUser, Allowlist types; `loginUrl(intent?)`, `pending()`, `register(username)`, `renameMe(username)`; drop `syncNow`, `SyncResult`), `lib/api/schema.d.ts` (`pnpm gen:api`), `Landing.svelte`, `ConnectButton.svelte` ("Sign in with Tidal"), `UserMenu.svelte` (rename field, Tidal user id line, no sync), `AdminPage.svelte` (emails, ignored entries, `Tidal linked` tag, no "Polled"), `routes/(app)/+layout.svelte` (banner, invite hint), `afterLogin.ts` doc, `Dashboard.svelte` (`imported_before_live`/`first_live`), `ImportPage.svelte`, `Genres.svelte`, `SpellingsPage.svelte`, `ScrobblingPage.svelte`, `NowPlaying.svelte`, `collage.ts` wording; `tests/e2e/fixtures.ts` Me shape; their unit tests.

**Interfaces:**
- Consumes: Task 4 routes and payloads.
- Produces: Landing shows, in order: `login_error` message (texts per code; `not_allowed` shows the Tidal id), the ChooseName form when `api.pending()` answers, else the sign-in button. ChooseName posts `register`, shows 409/422 inline, then `loadMe()`. It carries the spec's hint for existing users above the form. ConnectTidalBanner shows when `user.tidal_user_id == null` and links to `/auth/login?intent=attach`.

- [ ] **Step 1: Write the failing tests** (vitest): Landing renders each error code text and the Tidal id for `not_allowed`; Landing shows ChooseName when `pending` resolves, prefilled with `suggested_name`; ChooseName shows "That name is taken" on 409; banner visible only without `tidal_user_id`; UserMenu renames and shows the Tidal id, has no sync button; AdminPage adds by email and lists ignored entries; Dashboard uses the new summary keys; no component text matches `/last\.fm/i` except HistoryPage's source option label.
- [ ] **Step 2: Run** `pnpm test`. Expected: FAIL.
- [ ] **Step 3: Implement**.
- [ ] **Step 4: Run** `pnpm test && pnpm check`. Expected: PASS; `grep -rni "last\.fm\|lastfm" frontend/src` lists only `HistoryPage` (`'lastfm'` value and label), `schema.d.ts`/`client.ts` `ListenSource`.
- [ ] **Step 5: Commit** `feat(frontend): sign in with Tidal and choose a name`.

### Task 6: Helm, CI, README and chart

**Files:**
- Modify: `helm/tidalwave/values.yaml` (`poller`→`enrichment`, `secrets.tidalClientId`/`tidalClientSecret`, comments), `helm/tidalwave/templates/poller-cronjob.yaml` → rename to `enrich-cronjob.yaml` (`<fullname>-enrich`, component `enrich`, command `tidalwave-enrich`), `templates/secret.yaml`, `Chart.yaml` (description "Self-hosted multi-user Tidal listening tracker", keywords: drop `lastfm`, add `listenbrainz`, `scrobbling`), `.github/workflows/frontend.yml` (e2e backend env: Tidal placeholders instead of Last.fm), `README.md`, `backend/docker-compose.yml`/`.env` examples if they name Last.fm.

- [ ] **Step 1:** `helm template t helm/tidalwave --set secrets.sessionSecret=x` renders an `-enrich` CronJob with `tidalwave-enrich` and Secret keys `TIDALWAVE_TIDAL_CLIENT_ID`/`_SECRET`; no `poller`/`LASTFM` left (`helm template … | grep -ci "lastfm\|poller"` → 0). Run `helm lint`.
- [ ] **Step 2:** README: intro (scrobblers + Tidal sign-in), features, architecture diagram without Last.fm, Tidal app registration (developer.tidal.com, redirect URI, scope `user.read`), configuration and Secret tables, upgrading from 0.5 (attach via banner or `tidalwave-link-tidal`, how to find the Tidal user id, allowlist now emails, `poller` values renamed to `enrichment`), filling gaps with the Tidal data export import. `grep -ni "last\.fm\|lastfm" README.md` only in the upgrade notes and the historical source.
- [ ] **Step 3: Commit** `chore(helm): enrichment job and Tidal secrets` and `docs: describe Tidal sign-in and scrobbling` (two commits).

---

## After the plan (deploy, outside the PR's tasks)

- The `tidalwave-credentials` Secret is an ExternalSecret backed by Vault: the Tidal client id and secret go into Vault first, then the ExternalSecret template gets `TIDALWAVE_TIDAL_CLIENT_ID`/`_SECRET` (and drops the Last.fm keys), the values rename `poller:` to `enrichment:`, and the version bump goes in the same commit as the release.
- After rollout: attach the operator's profile (banner or `tidalwave-link-tidal`), sign in from a fresh browser, check a scrobble still lands.
