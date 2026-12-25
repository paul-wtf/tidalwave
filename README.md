# tidalwave

A self-hosted, multi-user listening tracker for Tidal users. Tidal has no
listening-history API, so tidalwave collects plays in two ways. Scrobblers send
them as they happen: the ListenBrainz plugin of the TidaLuna client on the
desktop and Pano Scrobbler on Android post each play to tidalwave with a
personal token. Older history comes in through imports (Spotify, ListenBrainz,
Apple Music or a Tidal data export). Users sign in with their Tidal account. A
Go backend aggregates the plays into per-user stats in Postgres and a
SvelteKit dashboard shows them. Access is gated and multi-user from day one:
each user sees only their own data. See the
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
- Genres and release years from MusicBrainz, with a page per genre. Missing track lengths and album covers come from MusicBrainz
  and Deezer. The enrichment job fetches a few of each per run.
- A race of the top ten artists on the Artists page, stepping through the
  selected range.
- Rolling, calendar and custom ranges, resolved in each user's timezone. The
  time strip at the bottom of every page shows the listening history. Drag its
  window to move the range, pick 7, 30 or 90 days, a year or all time, or
  enter dates.
- Search across artists, albums and tracks (`/` or Ctrl+K), in the rail on the
  left or, on a phone, from the bar at the top.
- A cover collage of the top albums of a range (3×3, 4×4 or 5×5) as a PNG
  download.
- Export of all your listens and merged spellings as CSV or JSON, and
  account deletion, from the account panel behind your user name.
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
- Imports of older history from Spotify's Extended streaming history, from
  ListenBrainz exports, from Apple Music's Play Activity and from a Tidal data
  export. Plays the user already has as listens are left out. An import can be
  undone as a whole.
- Merging spellings of one artist ("The National" and "National"), with
  suggestions, per user and undoable.
- An admin page that lists the accounts, deletes one with all its data,
  and adds email addresses to the allowlist at runtime.

## Architecture

```
TidaLuna / Pano Scrobbler ──POST /listenbrainz──► Go API ──upsert──┐
                                                                    ▼
MusicBrainz, Deezer ◄──lookups── enrich (CronJob) ──fills──► Postgres (listens)
                                                                    │ aggregates
                                                                    ▼
                                                  Go API /stats ◄── SvelteKit
```

Scrobblers post to `/listenbrainz` with a token. The enrich CronJob fills in
lengths, covers, genres and release years from MusicBrainz and Deezer; each
source can be turned off. Sign-in goes to Tidal and back; tidalwave keeps the
Tidal user id and discards the access token. There is no Redis: stats are
queried directly from Postgres.

## Stack

| Layer      | Tech                                                         |
| ---------- | ------------------------------------------------------------ |
| Backend    | Go 1.27 (`net/http`), pgx/v5, Goose                          |
| Frontend   | SvelteKit (`adapter-static`), TypeScript, Vite               |
| Database   | Postgres 16 (CNPG in production)                             |
| Tests      | `go test`, Playwright (E2E), Vitest (components)             |
| Packaging  | Docker images, Helm chart                                    |
| Deployment | FluxCD → RKE2 + Traefik + cert-manager + external-dns        |

## Local development

### Backend

Requires Go 1.27+ and a running PostgreSQL instance
(`docker-compose up -d` starts one on `localhost:5432`):

```bash
cd backend
go run ./cmd/tidalwave migrate
go run ./cmd/tidalwave serve
```

The API is available at `http://localhost:8080`.

See [`backend/README.md`](backend/README.md) for the full environment-variable
reference, the Tidal sign-in flow, and the enrichment, backfill and link scripts.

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

### Tidal app

Sign-in needs an app registered at [developer.tidal.com](https://developer.tidal.com).
Add this redirect URI to it, with the public address of your installation
(the same value as `config.publicBaseUrl`):

```
https://tidalwave.example.com/auth/tidal/callback
```

Enable the scope `user.read` on the app. tidalwave asks for nothing else and
reads only the account's Tidal user id, first name and email address, the
latter to check the allowlist. The client id and secret of the app go into
`secrets.tidalClientId` and `secrets.tidalClientSecret`.

### Helm install

```bash
helm install tidalwave helm/tidalwave \
  --namespace tidalwave --create-namespace \
  --set config.publicBaseUrl=https://tidalwave.example.com \
  --set secrets.databaseUrl='postgresql://user:pass@host:5432/tidalwave' \
  --set secrets.tidalClientId=<client-id> \
  --set secrets.tidalClientSecret=<client-secret> \
  --set secrets.sessionSecret=<random-string> \
  --set ingress.host=tidalwave.example.com
```

Required values:

| Value | Description |
| --- | --- |
| `config.publicBaseUrl` | Public HTTPS URL; used to build the Tidal redirect URI `<url>/auth/tidal/callback`. |
| `secrets.databaseUrl` | PostgreSQL connection URL (`postgresql://...`; `postgresql+asyncpg://...` is also accepted). |
| `secrets.tidalClientId` | Client id of the Tidal app. |
| `secrets.tidalClientSecret` | Client secret of the Tidal app. |
| `secrets.sessionSecret` | Strong random secret for signing session cookies. |
| `ingress.host` | Hostname for the Ingress rule. |

Postgres is external (CNPG-managed); the chart does not deploy a database.
The Ingress routes `/auth`, `/stats`, `/shares`, `/shared`, `/comparisons`,
`/merges`, `/imports` and `/listenbrainz` to the backend and everything else
to the frontend.

Link previews are on by default (`config.sharePreviews`). The Ingress then
also routes `/s/` to the backend, which serves share pages as the frontend's
`index.html` plus Open Graph tags and fetches that file from the frontend
Service inside the cluster. With `--set config.sharePreviews=false` share
pages come straight from the frontend and carry no preview.

Enrichment runs as a Kubernetes CronJob named `<release>-enrich`
(`*/5 * * * *` by default), which runs `/tidalwave enrich`. Adjust the schedule
with `--set enrichment.schedule='*/10 * * * *'` or disable it with
`--set enrichment.enabled=false`. Each run looks up missing track lengths,
album covers, artist genres and release years on MusicBrainz, and track
lengths and covers it did not find on Deezer. MusicBrainz gets up to
`enrichment.musicbrainzBudget` requests per kind of lookup (20 by default, one
request per second; for release years the budget counts albums), Deezer up to
`enrichment.deezerBudget` items (50). The job therefore needs to reach
`musicbrainz.org`, `coverartarchive.org` and `api.deezer.com`. A budget of 0
turns that source off; `enrichment.musicbrainzUrl` and `enrichment.deezerUrl`
point at mirrors. `tidalwave backfill-enrichment` runs the same lookups once
without budgets, for a backlog.

The weekly report is off by default. `--set weeklyReport.enabled=true` adds a
CronJob that runs `/tidalwave weekly-report` on the backend image every hour,
at minute 7 (`weeklyReport.schedule`, `weeklyReport.timeZone`, UTC by
default; the `timeZone` field needs Kubernetes 1.27). A run sends the report
of every user whose Monday has reached 08:00 in their own timezone and who
has not had that week's report yet, so each user gets the week that has just
ended, once, wherever they live. A run that fails or is missed is made up
by the next one, as long as it is still Monday for that user. Keep the
schedule hourly; a daily or weekly one misses most timezones. The job
posts to the Discord webhooks users saved, so it needs to reach
`discord.com` and `discordapp.com`, and so does the backend, which sends
the test message from the account panel. There is no report by mail: tidalwave
has no SMTP configuration.

Registration follows `config.registrationMode`. In `open` mode anyone with
a Tidal account may create a profile. In `allowlist` mode the allowlist holds
email addresses: the ones in `config.registrationAllowlist` (comma-separated)
plus the ones an admin adds on the admin page, which live in the database. Only
a Tidal account with one of these addresses, verified by Tidal, gets in; the
address is compared without regard to case and is not stored. Entries that are
not email addresses match nobody: the backend logs a warning for each at
startup and the admin page lists them as ignored. A Tidal account that already
has a profile signs in either way. The first profile is the admin.

Imports of older history accept uploads up to `config.importMaxMegabytes`
(100 MB by default). The chart sets `nginx.ingress.kubernetes.io/proxy-body-size`
on the Ingress to the same size unless `ingress.annotations` sets it already;
with another ingress controller, raise its body limit there. An upload waits
in the backend container's temp directory while it is imported, and needs no
outbound access.

linkhop is optional: `--set config.linkhopUrl=https://linkhop.example`
adds a link to every item that opens it as a search on that
[linkhop](https://github.com/paul-wtf/linkhop) instance.

To skip chart-managed secret creation, supply the credentials through an
existing Secret:

```bash
--set secrets.existingSecret=my-tidalwave-secret
```

The Secret must contain: `TIDALWAVE_DATABASE_URL`, `TIDALWAVE_TIDAL_CLIENT_ID`,
`TIDALWAVE_TIDAL_CLIENT_SECRET`, `TIDALWAVE_SESSION_SECRET`.

## Upgrading from 0.5

Release 0.5 and earlier signed in with Last.fm. Later releases sign in with
Tidal and have no Last.fm code left, apart from the `lastfm` label on listens
that came from it. The database migration runs as the chart's pre-upgrade hook.

- Register the Tidal app described under [Tidal app](#tidal-app) and replace the
  Last.fm keys of the Secret: `secrets.lastfmApiKey` and
  `secrets.lastfmApiSecret` become `secrets.tidalClientId` and
  `secrets.tidalClientSecret`. In an existing Secret, `TIDALWAVE_LASTFM_API_KEY`
  and `TIDALWAVE_LASTFM_API_SECRET` become `TIDALWAVE_TIDAL_CLIENT_ID` and
  `TIDALWAVE_TIDAL_CLIENT_SECRET`. The chart refuses to render without the
  Tidal values unless `secrets.existingSecret` is set.
- Rename the `poller:` block of your values to `enrichment:`. The keys stay the
  same (`enabled`, `schedule`, `musicbrainzBudget`, `musicbrainzUrl`,
  `deezerBudget`, `deezerUrl`). The CronJob is now `<release>-enrich`. Nothing
  reads Last.fm any more, so there is no polling.
- Existing profiles keep their name and all their data. Each user connects a
  Tidal account once: a user who still has a session from before sees the
  banner "Connect Tidal", which starts the Tidal sign-in and attaches the
  account to that profile.
- An admin can attach a Tidal account to a profile instead, for a user who has
  no session left:
  `kubectl exec deploy/<release>-backend -- /tidalwave link-tidal <name> <tidal-user-id>`,
  for example `/tidalwave link-tidal listener 42`. The user finds the Tidal user
  id on the page that asks a new account for its name, on the sign-in error
  page when the allowlist refuses the account, and, once signed in, in the
  account panel. Names match without regard to case. A profile that is already
  connected to another Tidal account keeps it unless the command gets
  `--replace`.
- Attaching, from the banner or with the command, takes a Tidal user id away
  from another profile only if that profile is empty: no listens, scrobble
  tokens, shares or imports. The empty profile is deleted. If it holds data,
  the attach is refused.
- The allowlist now holds email addresses. The migration deleted the old entries
  (Last.fm names), so refill it on the admin page or in
  `config.registrationAllowlist`. Names left in `config.registrationAllowlist`
  are ignored and logged at startup.
- Plays that reached no scrobbler can be filled in with a Tidal data export on
  the Import page.

## CI / CD

GitHub Actions workflows in [`.github/workflows/`](.github/workflows/) run on
[github.com/paul-wtf/tidalwave](https://github.com/paul-wtf/tidalwave). Pull
requests get the backend and frontend checks. Publishing a GitHub release
builds both images and pushes them to GHCR as
`ghcr.io/paul-wtf/tidalwave-backend` and `ghcr.io/paul-wtf/tidalwave-frontend`,
tagged with the release version and `latest`. A push to `master` that touches
`helm/` releases the chart through `helm/chart-releaser-action` into the Helm
repository at `https://paul-wtf.github.io/tidalwave`.
