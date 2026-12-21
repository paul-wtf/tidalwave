# Go backend

## Why

The tidalwave backend is currently a Python service running FastAPI, SQLAlchemy, and uvicorn. In production it sits around 100 to 150 MB of RAM while spending most of its time waiting on PostgreSQL and a few external APIs (MusicBrainz, Deezer, Tidal, Discord). The scheduled enrichment and weekly report CronJobs also pay Python's startup cost on every run.

Rewriting the backend in Go cuts the runtime footprint to a single static binary and aligns tidalwave with linkhop, which already runs on Go. The frontend, database schema, HTTP API, and environment variables stay as they are.

## Goals

- Replace the Python backend with a single Go binary (`tidalwave`) that serves the HTTP API, runs database migrations, and executes all maintenance and CronJob commands.
- Keep the HTTP API byte-compatible with `backend/openapi.json` so the SvelteKit frontend requires no changes.
- Keep existing user sessions, scrobble tokens, share links, compare invites, and merged spellings working across the switch.
- Adopt existing PostgreSQL databases migrated by Alembic (`b9c3e5f17a42`) into Goose without manual steps or data changes.
- Remove the Python codebase, tooling, and CI steps once parity is verified.

## Non-goals

- Changing any frontend code or API response shapes.
- Adding new endpoints or changing existing behaviour (for example, the deferred concurrent-rename 500 or Pano read endpoints).
- Running Python and Go side by side behind a reverse proxy in production.

## Layout and binary

During the migration branch, the Go module (`github.com/paul-wtf/tidalwave/backend`) lives in `backend/` next to the Python files:

- `backend/cmd/tidalwave/` holds the entry point and subcommand dispatch.
- `backend/internal/config/` parses `TIDALWAVE_*` environment variables.
- `backend/internal/db/` manages `pgxpool` and embedded Goose migrations.
- `backend/internal/auth/` handles session cookies, OAuth flow cookies, and auth middleware.
- `backend/internal/spellings/` implements normalization and artist, album, and track merges.
- `backend/internal/stats/` implements scopes, queries, details, habits, insights, year in review, comparisons, artist race, genres, decades, album runs, search, and now playing.
- `backend/internal/scrobble/` handles scrobble tokens, deduplication, submissions, and now playing updates.
- `backend/internal/imports/` parses Spotify, ListenBrainz, Apple Music, and Tidal exports and runs background imports.
- `backend/internal/musicbrainz/`, `internal/deezer/`, `internal/tidal/` wrap the external HTTP APIs.
- `backend/internal/enrich/` and `internal/ingest/` resolve track lengths, covers, genres, and release years.
- `backend/internal/reports/` builds and sends the weekly Discord report.
- `backend/internal/httpapi/` wires routes, CORS, error formatting, and handlers.
- `backend/internal/testdb/` provides isolated per-package test databases and OpenAPI response validation.

One binary covers all entry points via subcommands:

- `serve` (default): listens on `:8080`.
- `migrate`: adopts an Alembic database if present, then runs Goose migrations up.
- `healthcheck`: requests `http://127.0.0.1:8080/health` and exits non-zero on failure.
- `enrich`: runs budgeted enrichment for lengths, covers, genres, and years.
- `link-tidal <username> <tidal_user_id> [--replace]`: attaches a Tidal user ID to an existing profile.
- `backfill-durations [username]`, `backfill-covers`, `backfill-tags`, `backfill-years`, `backfill-enrichment`: unbudgeted backfills matching `cli.py`.
- `weekly-report`: sends due weekly Discord reports.

## Libraries

The server uses the Go standard library `net/http` with Go 1.22+ `ServeMux` routing and `log/slog` writing JSON logs at the level set by `TIDALWAVE_LOG_LEVEL`. Main imports `time/tzdata` so IANA timezones work inside a distroless container without system zoneinfo files.

Database access uses `github.com/jackc/pgx/v5` and `pgxpool` with hand-written SQL and a small internal helper for assembling dynamic `WHERE` clauses with positional placeholders. An ORM or `sqlc` fits poorly here because the stats queries compose arbitrary combinations of range bounds, entity filters, and sort orders. Migrations use `github.com/pressly/goose/v3` with embedded SQL files. Unicode folding and normalization use `golang.org/x/text`.

Tests use `github.com/pb33f/libopenapi-validator` to validate HTTP responses against `backend/openapi.json` (OpenAPI 3.1).

## Compatibility guarantees

### HTTP API

`backend/openapi.json` is frozen as the contract and maintained by hand once FastAPI is removed. All JSON structs match its snake_case field names and nullability:

- Lists always encode as `[]`, never `null`.
- Fields that Python emits as `null` are never tagged `omitempty`.
- Errors use `{"detail": "<message>"}` with the same HTTP status codes. Validation failures return 422 with a `{"detail": [...]}` array.
- CORS matches `ApiCors`: `/shared/*` allows `GET` from any origin; `/listenbrainz/*` allows `GET`, `POST`, and `OPTIONS` from any origin with `Authorization` and `Content-Type` headers, and folds duplicate slashes after `/listenbrainz/` (such as `/listenbrainz//1/...`). All other routes remain same-origin.
- Proxy headers (`X-Forwarded-Proto`, `X-Forwarded-For`) are respected wherever the backend inspects request URLs or client addresses.
- Uploads to `POST /imports` stream straight to a file in `TIDALWAVE_IMPORT_DIR` (or the system temp directory) while enforcing `TIDALWAVE_IMPORT_MAX_BYTES`, keeping memory usage flat even for 100 MiB files.

### Sessions and tokens

The session cookie `tw_session` stays compatible with itsdangerous `URLSafeSerializer(secret, salt="tidalwave-session")` encoding `{"uid": <id>}`:

```
base64url_nopad(compact_json) + "." + base64url_nopad(HMAC-SHA1(SHA1(salt + "signer" + secret), payload_b64))
```

Payloads prefixed with `.` are zlib-compressed before base64url encoding. Keeping this format means no user is logged out during deployment. The short-lived OAuth flow and pending cookies (`tw_tidal_flow`, `tw_pending`) use a Go-native signed format with the same expiration windows (10 and 30 minutes).

Scrobble tokens continue to be stored as lowercase hex SHA-256 digests (`scrobble_tokens.token_hash`). Share, compare-invite, and OAuth state tokens keep the same URL-safe random byte lengths as Python's `secrets.token_urlsafe`.

### Spelling and genre keys

`spelling_key`, `track_key`, and genre normalization feed deduplication, imports, comparisons, and merge suggestions. The Go implementation applies NFKD normalization, strips combining marks, folds case with `golang.org/x/text/cases.Fold()`, applies the same undecomposed character map (`ø`, `æ`, `œ`, `ł`, `đ`, `ð`), and strips Unicode non-word characters and underscores so that Go and Python produce identical keys.

### Configuration

All `TIDALWAVE_*` environment variables and defaults carry over unchanged. `TIDALWAVE_DATABASE_URL` strips the `+asyncpg` driver prefix if present so existing Kubernetes Secrets need no edits. Reading `.env` files from the working directory is dropped; configuration comes only from the environment.

### Database migrations and adoption

`internal/db/migrations/00001_baseline.sql` is generated from `pg_dump --schema-only --no-owner --no-privileges` of a fresh PostgreSQL 16 database migrated to Alembic head `b9c3e5f17a42`, with `alembic_version`, psql meta-commands (`\restrict`/`\unrestrict`), and `search_path` resets removed.

`tidalwave migrate` handles both fresh and existing databases:

1. If `alembic_version` exists and `goose_db_version` does not, it verifies that `alembic_version.version_num` equals `b9c3e5f17a42`. Any other revision aborts with a message telling the operator to run the last Python release's migration first.
2. It creates Goose's version table through Goose, records versions 0 and 1 as applied, and drops `alembic_version`.
3. It runs `goose up` for any newer migrations.

On an empty database, step 1 is skipped and `goose up` applies `00001_baseline.sql`.

### Outbound HTTP

A single shared `http.Client` with a 15-second timeout serves all outbound calls. MusicBrainz requests keep the `tidalwave/0.1.0` User-Agent and a shared 1 request/second rate limiter across goroutines. Deezer, Tidal, Discord, and per-run budgets match the Python backend.

## Testing and verification

1. **Unit and integration tests:** Every Python test suite is ported to Go against PostgreSQL 16. Each package gets an isolated test database, and HTTP route tests validate every response against `backend/openapi.json` via `libopenapi-validator`. A route-parity test loads `openapi.json` and verifies that every path and method is registered.
2. **Compatibility tests:** Cookie encoding and decoding are tested against vectors generated by the Python `itsdangerous` package. Spelling normalization is tested against Python-generated vectors covering accents, `ß`, `ø`, `ł`, `æ`, Japanese text, and emoji. Database adoption is tested by migrating a fresh database with Alembic, running `tidalwave migrate`, and comparing `pg_dump --schema-only` against a fresh Goose database.
3. **Live parity harness:** Before deleting the Python code, a throwaway harness seeds a realistic multi-user dataset (several thousand listens across years and timezones, merges, tags, years, covers, shares, comparisons) and runs the Python and Go servers side by side. It calls every GET endpoint across a matrix of ranges, filters, and sort orders and diffs normalized JSON responses. It also runs mutating endpoints (scrobbles, imports, merges, deletes) against separate copies of the database and diffs the resulting tables. Every difference is resolved before cut-over.

## Container image, CI, and Helm

The Dockerfile uses a multi-stage build (`golang:1.27` with `CGO_ENABLED=0 -trimpath -ldflags="-s -w"`) into `gcr.io/distroless/static-debian12:nonroot`, exposing port 8080, with `HEALTHCHECK CMD ["/tidalwave", "healthcheck"]`, `ENTRYPOINT ["/tidalwave"]`, and `CMD ["serve"]`.

`.github/workflows/backend.yml` switches to Go (`gofmt`, `go vet`, `go test ./...` against PostgreSQL 16) while keeping the `ghcr.io/<owner>/tidalwave-backend` image tags intact. `.github/workflows/frontend.yml` watches `backend/openapi.json` instead of `backend/src/tidalwave/**`.

The Helm chart updates the migration job to `["/tidalwave", "migrate"]`, the enrichment CronJob to `["/tidalwave", "enrich"]`, and the weekly report CronJob to `["/tidalwave", "weekly-report"]`. Backend default resource requests and limits are lowered to fit Go (32Mi request, 128Mi limit).

## Rollout and rollback

Deploying the new image triggers the Helm pre-upgrade migration job, which adopts the existing Alembic database into Goose without touching application tables. Existing session cookies and scrobble tokens remain valid.

Rolling back to the previous Python image tag works cleanly as long as no Goose migration beyond `00001_baseline.sql` has been applied.

## Cut-over

Once parity passes, the Python files are removed from `backend/`: `src/`, `tests/`, `migrations/`, `alembic.ini`, `pyproject.toml`, `uv.lock`, and `.python-version`. `backend/openapi.json` and `backend/docker-compose.yml` stay.
