# tidalwave

**Self-hosted, multi-user listening tracker for Tidal users.** Tidal has no
listening-history API, so tidalwave collects plays in two ways. Scrobblers send
them directly: the ListenBrainz plugin of the TidaLuna client on the desktop and
Pano Scrobbler on Android post each play to tidalwave with a personal token.
Users who scrobble from the Tidal app to Last.fm can also connect that account,
and tidalwave polls `user.getRecentTracks` for as long as Last.fm lets the API
key read (since 2026-12-01 that needs Last.fm Pro on the key owner's account).
Sign-in goes through Last.fm either way. A FastAPI backend aggregates the plays
into per-user stats in Postgres and a SvelteKit dashboard shows them. Access is
gated and multi-user from day one: each user sees only their own data. See the
[design spec](docs/superpowers/specs/2026-06-17-tidalwave-listening-tracker-design.md)
for full background and the
[stats extensions spec](docs/superpowers/specs/2026-11-06-stats-extensions-design.md)
for the detail pages and Insights.

## Features

- Overview with totals, their change against the previous period, trends over
  time, the listening clock, weekdays, top lists, recent listens and the
  track that is playing right now.
- A page for every artist, album and track, with album covers and search
  links to Spotify, Tidal, Apple Music, YouTube Music and Deezer. With a
  [linkhop](https://github.com/paul-wtf/linkhop) instance configured, one
  more link finds the item on every service at once.
- Insights: on this day, streaks and records, milestones, a listening
  heatmap, a weekday by hour grid, genres, listens by release decade,
  albums played through and discoveries.
- Direct scrobbling: each user creates tokens on the Scrobbling page, one per
  device, and enters tidalwave's address in TidaLuna or Pano Scrobbler. Plays
  arrive with their length, and the overview shows the track that is playing.
- Genres from Last.fm's artist tags or MusicBrainz, with a page per genre,
  and release years from MusicBrainz. Missing track lengths and album covers
  come from MusicBrainz and Deezer. The poller fetches a few of each per run.
- A race of the top ten artists on the Artists page, stepping through the
  selected range.
- Rolling, calendar and custom ranges, resolved in each user's timezone.
- Search across artists, albums and tracks from the header (`/` or Ctrl+K).
- A cover collage of the top albums of a range (3×3, 4×4 or 5×5) as a PNG
  download.
- Export of all your listens and merged spellings as CSV or JSON, and
  account deletion, from the user menu.
- Read-only share links, revocable from a list. A link covers all time, a
  fixed range, or a range that keeps moving, such as the last 30 days.
- Link previews for share links: a chat app shows whose listening it is,
  the range, the listen count, the top artist and a cover.
- Comparisons between two users who both agreed: one sends an invite
  link, the other accepts, and both see how much their listening
  overlaps in a range, the artists they share and the ones only one of
  them played. Either side can end it.
- A weekly report to Discord: each user can save a webhook and gets
  last week's listening, top artist, top track and new artists every
  Monday from 08:00 in their own timezone.
- A year in review at `/year/<yyyy>`: totals, top artists, tracks and
  albums, month by month, the busiest day, the first and last listen, new
  artists, genres, decades, the longest streak and albums played through.
  It can be shared as a link for that year.
- Imports of older history from Spotify's Extended streaming history and
  from ListenBrainz exports, with plays Last.fm already has left out. An
  import can be undone as a whole.
- Merging spellings of one artist ("The National" and "National"), with
  suggestions, per user and undoable.
- An admin page that lists the accounts, deletes one with all its data,
  and adds names to the allowlist at runtime.

## Architecture

```
TidaLuna / Pano Scrobbler ──POST /listenbrainz──► FastAPI ──┐
Tidal app ──scrobbles──► Last.fm ◄──polls── poller (CronJob) ┤ upsert
                MusicBrainz, Deezer ◄──lookups──┘            ▼
                                                   Postgres (listens)
                                                             │ aggregates
                                                             ▼
                                          FastAPI /stats ◄── SvelteKit
```

Scrobblers post to `/listenbrainz` with a token. The poller reads Last.fm while
it answers, then fills in lengths, covers, genres and release years from
Last.fm, MusicBrainz and Deezer; each source can be turned off. There is no
Redis: stats are queried directly from Postgres.

## Stack

| Layer      | Tech                                                              |
| ---------- | ----------------------------------------------------------------- |
| Backend    | Python 3.12 (uv), FastAPI, SQLAlchemy 2 (async), asyncpg, Alembic |
| Frontend   | SvelteKit (`adapter-static`), TypeScript, Vite                    |
| Database   | Postgres 16 (CNPG in production)                                  |
| Tests      | pytest, Playwright (E2E), Vitest (components)                     |
| Packaging  | Docker images, Helm chart                                         |
| Deployment | FluxCD → RKE2 + Traefik + cert-manager + external-dns             |

## Local development

### Backend

Requires [uv](https://docs.astral.sh/uv/) and a running PostgreSQL instance
(`docker-compose up -d` starts one on `localhost:5432`):

```bash
cd backend
uv sync
uv run alembic upgrade head
uv run uvicorn tidalwave.main:app --port 8080
```

The API is available at `http://localhost:8080`.

See [`backend/README.md`](backend/README.md) for the full environment-variable
reference, Last.fm connect flow, and poller/backfill scripts.

### Frontend

Requires Node 24+ and [pnpm](https://pnpm.io/):

```bash
cd frontend
pnpm install
pnpm gen:api          # generate typed client from backend/openapi.json
pnpm dev              # http://localhost:5173
```

## Deployment

The Helm chart is in [`helm/tidalwave/`](helm/tidalwave/).

```bash
helm install tidalwave helm/tidalwave \
  --namespace tidalwave --create-namespace \
  --set config.publicBaseUrl=https://tidalwave.example.com \
  --set secrets.databaseUrl='postgresql+asyncpg://user:pass@host:5432/tidalwave' \
  --set secrets.lastfmApiKey=<key> \
  --set secrets.lastfmApiSecret=<secret> \
  --set secrets.sessionSecret=<random-string> \
  --set ingress.host=tidalwave.example.com
```

Required values:

| Value | Description |
| --- | --- |
| `config.publicBaseUrl` | Public HTTPS URL; used to build the Last.fm OAuth callback. |
| `secrets.databaseUrl` | Async SQLAlchemy URL (`postgresql+asyncpg://...`). |
| `secrets.lastfmApiKey` | Last.fm API key (obtain at last.fm/api/account/create). |
| `secrets.lastfmApiSecret` | Last.fm API secret. |
| `secrets.sessionSecret` | Strong random secret for signing session cookies. |
| `ingress.host` | Hostname for the Ingress rule. |

**Postgres** is external (CNPG-managed); the chart does not deploy a database.
The Ingress routes `/auth`, `/stats`, `/shares`, `/shared`, `/comparisons`,
`/merges`, `/imports` and `/listenbrainz` to the backend and everything else
to the frontend.

**Link previews** are on by default (`config.sharePreviews`). The Ingress then
also routes `/s/` to the backend, which serves share pages as the frontend's
`index.html` plus Open Graph tags and fetches that file from the frontend
Service inside the cluster. With `--set config.sharePreviews=false` share
pages come straight from the frontend and carry no preview.

**Poller** runs as a Kubernetes CronJob (`*/5 * * * *` by default). Adjust the
schedule with `--set poller.schedule='*/10 * * * *'` or disable with
`--set poller.enabled=false`. Each run also looks up missing track lengths,
album covers, artist genres and release years: on Last.fm while it answers,
then on MusicBrainz, then on Deezer for lengths and covers. MusicBrainz gets
up to `poller.musicbrainzBudget` requests per kind of lookup (20 by default,
one request per second), Deezer up to `poller.deezerBudget` items (50). The
poller therefore needs to reach `musicbrainz.org`, `coverartarchive.org` and
`api.deezer.com` as well as Last.fm. A budget of 0 turns that source off;
`poller.musicbrainzUrl` and `poller.deezerUrl` point at mirrors.
`tidalwave-backfill-enrichment` runs the same lookups once without budgets,
for a backlog.

**Weekly report** is off by default. `--set weeklyReport.enabled=true` adds a
CronJob that runs `tidalwave-weekly-report` on the backend image every hour,
at minute 7 (`weeklyReport.schedule`, `weeklyReport.timeZone`, UTC by
default; the `timeZone` field needs Kubernetes 1.27). A run sends the report
of every user whose Monday has reached 08:00 in their own timezone and who
has not had that week's report yet, so each user gets the week that has just
ended, once, wherever they live. A run that fails or is missed is made up
by the next one, as long as it is still Monday for that user. Keep the
schedule hourly; a daily or weekly one misses most timezones. The job
posts to the Discord webhooks users saved, so it needs to reach
`discord.com` and `discordapp.com`, and so does the backend, which sends
the test message from the user menu. There is no report by mail: tidalwave
has no SMTP configuration.

**Registration** follows `config.registrationMode`. In `allowlist` mode the
names in `config.registrationAllowlist` may sign up, plus the names an admin
adds on the admin page, which live in the database. The first account is the
admin.

**Imports** of older history accept uploads up to `config.importMaxMegabytes`
(100 MB by default). The chart sets `nginx.ingress.kubernetes.io/proxy-body-size`
on the Ingress to the same size unless `ingress.annotations` sets it already;
with another ingress controller, raise its body limit there. An upload waits
in the backend container's temp directory while it is imported, and needs no
outbound access.

**linkhop** is optional: `--set config.linkhopUrl=https://linkhop.example`
adds a link to every item that opens it as a search on that
[linkhop](https://github.com/paul-wtf/linkhop) instance.

Alternatively, supply credentials via an existing Secret and skip chart-managed
secret creation:

```bash
--set secrets.existingSecret=my-tidalwave-secret
```

The Secret must contain: `TIDALWAVE_DATABASE_URL`, `TIDALWAVE_LASTFM_API_KEY`,
`TIDALWAVE_LASTFM_API_SECRET`, `TIDALWAVE_SESSION_SECRET`.

## CI / CD

GitHub Actions workflows in [`.github/workflows/`](.github/workflows/) run on
[github.com/paul-wtf/tidalwave](https://github.com/paul-wtf/tidalwave). Pull
requests get the backend and frontend checks. Publishing a GitHub release
builds both images and pushes them to GHCR as
`ghcr.io/paul-wtf/tidalwave-backend` and `ghcr.io/paul-wtf/tidalwave-frontend`,
tagged with the release version and `latest`. A push to `master` that touches
`helm/` releases the chart through `helm/chart-releaser-action` into the Helm
repository at `https://paul-wtf.github.io/tidalwave`.
