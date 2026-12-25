# tidalwave backend

tidalwave is a self-hosted, multi-user listening tracker for Tidal. Tidal does not expose a listening-history API, so plays reach tidalwave from scrobblers, which post to the ListenBrainz-compatible endpoint under `/listenbrainz`, and from imports of older history. The backend is a Go service backed by PostgreSQL (`pgx/v5`, Goose migrations). It handles sign-in with Tidal, scrobble ingestion, imports, stats aggregation, and shareable read-only links.

`backend/openapi.json` is the hand-maintained OpenAPI 3.1 contract shared with the frontend (`pnpm gen:api`). Route tests validate responses against it and verify that every path and method in `openapi.json` is registered.

## Local development

**Prerequisites:** Go 1.27+ and a running PostgreSQL instance.

The easiest way to get Postgres is via Docker Compose:

```bash
docker-compose up -d        # starts postgres:16 on localhost:5432
```

Then run migrations and start the server:

```bash
go run ./cmd/tidalwave migrate
go run ./cmd/tidalwave serve
```

The API is now available at `http://localhost:8080`. Pass `-addr 127.0.0.1:8080` to `serve` to bind a different address.

`tidalwave migrate` applies embedded Goose migrations. On an existing database last migrated by Alembic (`b9c3e5f17a42`), it records Goose versions 0 and 1, drops `alembic_version`, and runs any newer migrations.

## Environment variables

All settings are read from environment variables prefixed with `TIDALWAVE_`.

| Variable | Default | Description |
|---|---|---|
| `TIDALWAVE_DATABASE_URL` | `postgresql+asyncpg://tidalwave:tidalwave@localhost:5432/tidalwave` | PostgreSQL connection URL. A `+asyncpg` driver prefix is stripped automatically. |
| `TIDALWAVE_TIDAL_CLIENT_ID` | *(empty)* | Client id of the app registered at https://developer.tidal.com. |
| `TIDALWAVE_TIDAL_CLIENT_SECRET` | *(empty)* | Client secret of that app. |
| `TIDALWAVE_TIDAL_AUTH_URL` | `https://login.tidal.com/authorize` | Tidal's authorization endpoint, where `/auth/login` sends the browser. |
| `TIDALWAVE_TIDAL_TOKEN_URL` | `https://auth.tidal.com/v1/oauth2/token` | Tidal's token endpoint, where the callback exchanges the code. |
| `TIDALWAVE_TIDAL_API_URL` | `https://openapi.tidal.com/v2` | Base URL of Tidal's API; the callback reads `<url>/users/me` from it. |
| `TIDALWAVE_PUBLIC_BASE_URL` | `http://localhost:8080` | Public base URL of this service. The Tidal redirect URI is `<url>/auth/tidal/callback`, so it must be registered with the Tidal app and reachable by the browser completing the sign-in. Cookies are marked `Secure` when it starts with `https`. |
| `TIDALWAVE_REGISTRATION_MODE` | `allowlist` | Controls who may create a profile. `open` allows any Tidal account; `allowlist` restricts to Tidal accounts whose verified email address is on the allowlist. A Tidal account that already has a profile signs in in either mode. |
| `TIDALWAVE_REGISTRATION_ALLOWLIST` | *(empty)* | Comma-separated email addresses permitted to register when `REGISTRATION_MODE=allowlist`. Example: `alice@example.com,bob@example.com`. Entries that are not email addresses are ignored, with one warning per entry at startup. Admins can allow more addresses at runtime on the admin page; those are stored in the database. An address on either list may register, compared without regard to case. |
| `TIDALWAVE_SESSION_SECRET` | `dev-insecure-change-me` | Secret used to sign the session cookie and the cookies of a sign-in in progress with itsdangerous. **Must be set to a strong random value in production.** |
| `TIDALWAVE_FRONTEND_URL` | *(empty)* | Base URL the backend fetches the frontend's `index.html` from, to serve `/s/<token>` with link-preview tags. Needs the ingress to route `/s/` to the backend. Empty: `/s/<token>` on the backend answers with a small page that carries the tags and forwards to `/?share=<token>`. |
| `TIDALWAVE_LINKHOP_URL` | *(empty)* | Base URL of a [linkhop](https://github.com/paul-wtf/linkhop) instance, `http://` or `https://`. When set, the frontend shows one more icon next to the platform links, which opens `<url>/?q=<artist title>` there. Empty: no icon. |
| `TIDALWAVE_MUSICBRAINZ_URL` | `https://musicbrainz.org/ws/2` | Base URL of the MusicBrainz API, which the enrichment run asks for track lengths, covers, genres and release years. Point it at a mirror if you run one. |
| `TIDALWAVE_MUSICBRAINZ_BUDGET` | `20` | Requests to MusicBrainz per kind of lookup in one enrichment run; for release years, albums. MusicBrainz allows one request per second, so the budget bounds how long a run takes. A genre lookup takes at least two requests, so a run looks up half as many artists as the budget. `0` turns MusicBrainz off. |
| `TIDALWAVE_DEEZER_URL` | `https://api.deezer.com` | Base URL of the Deezer API, the fallback for track lengths and covers that MusicBrainz does not know. |
| `TIDALWAVE_DEEZER_BUDGET` | `50` | Items per kind of lookup that one enrichment run asks Deezer for. `0` turns Deezer off. |
| `TIDALWAVE_IMPORT_MAX_BYTES` | `104857600` | Largest history file a user may upload to `/imports`, 100 MB by default. Larger uploads get 413. A zip may unpack to twenty times this. |
| `TIDALWAVE_IMPORT_DIR` | *(empty)* | Directory where uploads wait while they are imported; each file is deleted when its import ends. Empty: the system temp directory. |
| `TIDALWAVE_LOG_LEVEL` | `INFO` | Structured JSON log level (`DEBUG`, `INFO`, `WARNING`, `ERROR`). |

## Sign in with Tidal

Tidal's OAuth 2.1 authorization code flow with PKCE, scope `user.read`. tidalwave reads the account's Tidal user id, first name and email address, uses the email address for the allowlist check only, and discards the access token. Neither the token nor the email address is stored.

1. Register an app at https://developer.tidal.com with the redirect URI `<TIDALWAVE_PUBLIC_BASE_URL>/auth/tidal/callback` and the scope `user.read` enabled. Set `TIDALWAVE_TIDAL_CLIENT_ID` and `TIDALWAVE_TIDAL_CLIENT_SECRET`.
2. A user visits `GET /auth/login`. The server stores the PKCE verifier, a random `state` and the intent in a signed cookie that is valid for 10 minutes, and redirects the browser to Tidal's authorization page. `GET /auth/login?intent=attach` starts the same flow for a signed-in profile that has no Tidal account yet (step 5); it answers 401 without a session.
3. Tidal redirects back to `GET /auth/tidal/callback?code=<code>&state=<state>`. The server checks `state` against the cookie, exchanges the code at the token endpoint, and reads `/users/me` for the Tidal user id, `email`, `emailVerified` and `firstName`.
4. If a profile has that Tidal user id, the server sets an `httponly` session cookie and redirects to `/`.
5. With the attach intent, the Tidal user id is put on the signed-in profile and the server redirects to `/`. If another profile already holds that id, it is deleted when it is empty (no listens, scrobble tokens, shares or imports) and the attach is refused otherwise.
6. For an unknown Tidal user id the registration rules apply: with `TIDALWAVE_REGISTRATION_MODE=open` any account may register; with `allowlist`, the account needs a verified email address that is on `TIDALWAVE_REGISTRATION_ALLOWLIST` or was added by an admin. If it may register, the server keeps the Tidal user id and first name in a second signed cookie (valid for 30 minutes) and redirects to `/`, where the user picks a public name.
7. `GET /auth/pending` returns `{"suggested_name", "tidal_user_id"}` for that waiting sign-in (404 without one). The suggestion is the Tidal first name reduced to the allowed characters, or `listener`. `POST /auth/register` with `{"username": "..."}` creates the profile, sets the session cookie and returns the same body as `GET /auth/me` with status 201. The first profile becomes admin.
8. A public name is 2 to 30 characters from `A-Z a-z 0-9 _ . -` and unique without regard to case. A taken name is a 409, an invalid one a 422. `PATCH /auth/me/username` renames the signed-in profile under the same rules; share links are token based and keep working.
9. `POST /auth/logout` clears the session cookie.

A sign-in that fails ends on `/?login_error=<code>` and never on an error body:

| Code | Cause |
|---|---|
| `denied` | Tidal reported an error, for example the user declined the consent. |
| `expired` | The sign-in cookie is missing or older than 10 minutes, the `state` does not match, the code is missing, or an attach came without a session. |
| `tidal` | Tidal rejected the code exchange or the `/users/me` request, or could not be reached. |
| `not_allowed` | Registration is closed to this account. The URL also carries `tidal_id=<id>`, which an admin needs for `tidalwave-link-tidal`. |
| `in_use` | An attach was refused because the Tidal account belongs to a profile that has data. |

## Endpoints

### Health

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/health` | None | Returns `{"status": "ok"}`. |

### Auth

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/auth/login` | None (`intent=attach`: Session) | Redirects to Tidal's authorization page. `?intent=attach` connects a Tidal account to the signed-in profile. |
| `GET` | `/auth/tidal/callback` | None | Receives Tidal's `code` and `state`, signs in, attaches or starts a registration, and redirects to `/`. Failures redirect to `/?login_error=<denied\|expired\|tidal\|not_allowed\|in_use>` (see [Sign in with Tidal](#sign-in-with-tidal)). |
| `GET` | `/auth/pending` | Pending sign-in cookie | `{"suggested_name", "tidal_user_id"}` of the Tidal account waiting for a name, 404 without one. |
| `POST` | `/auth/register` | Pending sign-in cookie | Creates the profile for that Tidal account from `{"username": "..."}` and signs in. 201 with the body of `GET /auth/me`, 409 for a taken name, 422 for an invalid one, 404 without a pending sign-in. |
| `POST` | `/auth/logout` | None | Clears session cookie. |
| `GET` | `/auth/config` | None | Settings the static frontend reads at start, also in share views: `{"linkhop_url": <url or null>}`. |
| `GET` | `/auth/me` | Session | `username`, `is_admin`, `timezone`, `tidal_user_id` (`null` until a Tidal account is connected) and `weekly_report_webhook`, the saved Discord webhook masked (`https://discord.com/api/webhooks/1234…/…wxyz`) or `null`. |
| `PATCH` | `/auth/me` | Session | Sets the timezone: `{"timezone": "<IANA name>"}`, 422 for an unknown name. |
| `PATCH` | `/auth/me/username` | Session | Renames the profile: `{"username": "..."}`, with the rules of a public name. 409 for a taken name, 422 for an invalid one. Returns the same body as `GET /auth/me`. |
| `PUT` | `/auth/me/webhook` | Session | Saves the Discord webhook for the weekly report: `{"url": "https://discord.com/api/webhooks/<id>/<token>"}`. `discordapp.com` works as well; any other address is a 422. Returns the same body as `GET /auth/me`. |
| `DELETE` | `/auth/me/webhook` | Session | Clears the webhook. Returns the same body as `GET /auth/me`. |
| `POST` | `/auth/me/webhook/test` | Session | Posts a short test message to the saved webhook. 204 on success, 409 without a webhook, 502 when Discord refuses it or cannot be reached. |
| `DELETE` | `/auth/me` | Session | Deletes the user with everything they own (listens, scrobble tokens, shares, comparisons, invites, imports), and clears the session cookie. The shared `album_art` and `track_durations` caches stay. |
| `GET` | `/auth/export` | Session | Streams every listen of the user as a download. `format=csv` or `format=json`. The CSV has one row per listen; the JSON is `{"listens": [...], "merges": [...], "album_merges": [...], "track_merges": [...]}`. `format=csv&part=merges` downloads the merged artist spellings as a file of their own (`tidalwave-<user>-merges.csv`); `part=merges` with JSON is a 422. Artist merges have `variant`, `canonical` and `merged_at` (ISO-8601, UTC); album and track merges add `artist`. Listen fields: `played_at` (ISO-8601, UTC), `artist`, `track`, `album`, `track_mbid`, `artist_mbid`, `album_mbid`, `duration_sec`, `artist_raw` (the spelling the listen arrived with; `artist` is the name it is merged into), `track_title_raw`, `album_raw`, `source` (see [Imports](#imports-session-gated)) and `loved`. |

### Scrobbling

Users create one token per device on the Scrobbling page. A scrobbler sends it as `Authorization: Token <token>` or as `?token=`.

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/auth/scrobble-tokens` | Session | The user's tokens: `id`, `label`, `created_at`, `last_used_at`. |
| `POST` | `/auth/scrobble-tokens` | Session | Creates a token from an optional `{"label": "..."}` (at most 40 characters) and returns it once as `token`, next to the fields above. |
| `DELETE` | `/auth/scrobble-tokens/{id}` | Session | Revokes a token. 404 for an unknown one. |
| `GET` | `/listenbrainz/1/validate-token` | Token | ListenBrainz-compatible check. `{"valid": true, "user_name": <username>}` for a good token. |
| `POST` | `/listenbrainz/1/submit-listens` | Token | ListenBrainz-compatible submission. A `playing_now` submission sets what the user is playing now; other submissions store the listens. 401 for an invalid token, 400 for a body that is not a valid submission. |

### Stats (session-gated, requires a valid session cookie)

Every endpoint takes a range, either as instants (`since`, `until`: ISO-8601
datetimes, `until` exclusive) or as local dates in the user's timezone
(`start`, `end`: `YYYY-MM-DD`, `end` exclusive). Mixing the two is a 422.
Hours, weekdays, days and period buckets are computed in the user's timezone
(UTC until one is set). `limit` is capped at 500.

| Method | Path | Extra query params | Description |
|---|---|---|---|
| `GET` | `/stats/summary` | `compare`, `calendar` (`week`\|`month`\|`year`) | `total_listens`, `distinct_artists`, `distinct_tracks`, `distinct_albums`, `total_seconds`. With `compare=true` also `previous`, the same totals for the period before (`null` for all time). |
| `GET` | `/stats/top-artists` | `limit` (default 20), `genre` | Top artists by listen count, each with the cover of their most-listened album. `genre` keeps the artists with that tag. |
| `GET` | `/stats/top-tracks` | `limit`, `artist`, `album`, `track` | Top tracks by listen count. |
| `GET` | `/stats/top-albums` | `limit`, `artist`, `album`, `track` | Top albums by listen count, keyed by `(artist, album)`, with cover. |
| `GET` | `/stats/recent` | `limit` (default 50), `artist`, `album`, `track` | Most recent listens. |
| `GET` | `/stats/clock` | | 24 listen counts by hour of day. |
| `GET` | `/stats/weekday` | | 7 listen counts by ISO weekday (index 0 = Monday). |
| `GET` | `/stats/hour-weekday` | | 7 rows (Monday to Sunday) of 24 hourly listen counts. |
| `GET` | `/stats/history` | `bucket` (`day`\|`week`\|`month`, default `day`) | Chronological series: `[{"period": <iso>, "count": N}]`. |
| `GET` | `/stats/metrics-over-time` | `bucket`, `artist`, `album`, `track`, `genre` | Per period: listens, distinct artists and albums, seconds. `genre` keeps the listens of artists with that tag. |
| `GET` | `/stats/search` | `q` | Up to five artists, albums and tracks whose name contains `q`, ignoring case. Ordered by listens in the range, then by listens overall; `count` is the listens in the range. |
| `GET` | `/stats/artist` | `artist` | Detail for one artist: listens, seconds, rank, first and last listen, cover. 404 without any listen. |
| `GET` | `/stats/album` | `artist`, `album` | Detail for one album. |
| `GET` | `/stats/track` | `artist`, `track` | Detail for one track, with its most-listened album. |
| `GET` | `/stats/artist-race` | `bucket` (`day`\|`week`\|`month`), `limit` (default 10) | The whole race of the top artists in one response: `{"bucket", "periods": [<iso>], "artists": [{"artist", "image_url", "totals": [N per period]}]}`. `totals` are running listen counts since the start of the range. It lists every artist that is among the top `limit` at the end of some period, so ranking them by their total at a period gives the top `limit` of that period. Without `bucket` the server picks days for ranges up to 92 days and months beyond. |
| `GET` | `/stats/album-runs` | `limit`, `artist`, `album` | Times an album was played through, newest first: `{"total": N, "runs": [{"artist", "album", "started_at", "tracks", "listens", "seconds", "image_url"}]}`. A run is at least six different tracks of one album in a row with pauses of at most ten minutes, a heuristic, because tidalwave does not know how many tracks an album has. `artist` and `album` keep the runs of one album. |
| `GET` | `/stats/decades` | | Listens by the decade their album first came out: `{"decades": [{"decade": 1990, "listens": N}], "known": N, "unknown": N, "pending": N}`. Decades between the first and the last one are listed even when empty. `unknown` counts the listens without a known year, and `pending` the part of them that carries a MusicBrainz id and has not been looked up yet. |
| `GET` | `/stats/discoveries` | `limit` | New artists, new tracks and rediscoveries in the range. |
| `GET` | `/stats/genres` | `limit` | Genres ranked by the listens of their artists: `{"genres": [{"genre", "listens", "artists"}], "artists": N, "tagged_artists": M}`. An artist's listens count in full for each of its first three tags. `artists` is the number of artists in the range and `tagged_artists` how many of them have been looked up on MusicBrainz, so a client can tell when the ranking is still filling in. |
| `GET` | `/stats/genre` | `genre` | Totals for one genre in the range: listens, seconds and artists. 404 when no artist the user has listened to carries the tag among its first three. |
| `GET` | `/stats/records` | | Longest and current streak, busiest day, longest session. |
| `GET` | `/stats/heatmap` | | Listens per day, at most 366 days. |
| `GET` | `/stats/on-this-day` | | Listens on today's date in earlier years. Ignores the range parameters. |
| `GET` | `/stats/now-playing` | | The track a scrobbler last reported as playing now (`track`, `artist`, `album`, `image_url`), or `null`. Takes no range. It lasts for the track's length when the scrobbler sent it and for 10 minutes otherwise, and ends earlier when the scrobble of that track arrives. |
| `GET` | `/stats/milestones` | | Round listen counts reached so far and the next one. Ignores the range parameters. |
| `GET` | `/stats/sources` | | Imported listens in the range: `{"imported", "imported_before_live", "first_live", "sources": [{"source", "listens"}]}`. A live listen has the source `scrobble`, or `lastfm` for history that came from Last.fm before sign-in moved to Tidal; the other sources count as imported. `first_live` is the time of the first live listen in the range (`null` without one) and `imported_before_live` counts the imported listens older than that. |
| `GET` | `/stats/years` | | The years with listens, newest first: `[{"year", "listens"}]`, in the user's timezone. Ignores the range parameters. |
| `GET` | `/stats/year/{year}` | | Everything the year in review shows, in one response: `summary`, `previous` (last year's summary), `top_artists`, `top_tracks`, `top_albums` (ten each), `months` (twelve, each with `listens`, `seconds`, `artists`, `top_artist`), `busiest_day` (`date`, `listens`, `top_artist`), `first_listen` and `last_listen`, `new_artists` (`count`, `top`), `genres`, `decades`, `longest_streak` and `album_runs`, all for the calendar year in the user's timezone. Ignores the range parameters. A year without listens returns zeros and `null`s. |

### Admin (admins only)

Every route answers 401 without a session and 403 for users who are not
admins. The first profile created is the admin.

| Method | Path | Description |
|---|---|---|
| `GET` | `/auth/admin/users` | Every account: `id`, `username`, `is_admin`, `tidal_linked` (whether a Tidal account is connected), `created_at` and `listens`. |
| `DELETE` | `/auth/admin/users/{id}` | Deletes another account the way `DELETE /auth/me` does. 409 for the admin's own id, 404 for an unknown one. |
| `GET` | `/auth/admin/allowlist` | `{"mode": "open"\|"allowlist", "entries": [{"email", "fixed", "ignored", "added_at"}]}`. `fixed` entries come from `TIDALWAVE_REGISTRATION_ALLOWLIST`. `ignored` marks an entry from there that is not an email address and so matches nobody. `added_at` is `null` for `fixed` entries. |
| `POST` | `/auth/admin/allowlist` | Adds `{"email": "..."}`, which has to be an email address (422 otherwise). 409 when the address is already on either list, in any case. |
| `DELETE` | `/auth/admin/allowlist/{email}` | Removes an address added at runtime. 409 for an entry from the environment, 404 for an unknown one. Existing accounts stay. |

### Comparisons (session-gated)

Two users see each other's listening only after one of them accepted the
other's invite. Either side can end it.

| Method | Path | Description |
|---|---|---|
| `GET` | `/comparisons` | `{"pairs": [{"id", "partner", "created_at"}], "invites": [{"token", "created_at"}]}`, the open invites being the user's own. |
| `POST` | `/comparisons/invites` | Creates an invite token. It works once. |
| `GET` | `/comparisons/invites/{token}` | `{"inviter", "own"}` for an open invite, 404 for a used, revoked or unknown one. |
| `POST` | `/comparisons/invites/{token}/accept` | Stores the pair and returns it. 409 for one's own invite or when the two already compare; the invite then stays open. |
| `DELETE` | `/comparisons/invites/{token}` | Revokes one of the user's open invites. |
| `GET` | `/comparisons/{id}` | Takes the range parameters of `/stats`, resolved in the viewer's timezone, and `limit` (default 10, at most 50). Returns `overlap`, `listens` (`you`, `partner`), `shared_artists`, `shared` (`artist`, `you`, `partner`), `only_you` and `only_partner` (`artist`, `count`). `overlap` is the sum over all artists of the smaller of the two listen shares, from 0 (no artist in common) to 1 (the same mix), and `null` while one side has no listens. Artists match across the pair by the key the spelling suggestions use (see `/merges`), so "The National" and "National" count as one artist; spellings of one side that share a key count together. `shared` and `only_you` name an artist in the viewer's spelling, `only_partner` in the partner's. 404 for anyone outside the pair. |
| `DELETE` | `/comparisons/{id}` | Ends the pair, from either side. |

### Spellings (session-gated)

Scrobblers sometimes report one artist in several spellings. A user can merge
them into one name. A merge rewrites `listens.artist` to that name and keeps
the original in `listens.artist_raw`, so every query follows without a
change and undoing a merge restores the spelling. Scrobbles and imports
apply merges to new listens. Covers, tags, release years and durations that
the variants already have are copied to the merged name.

| Method | Path | Description |
|---|---|---|
| `GET` | `/merges` | `{"suggestions": [{"names": [{"artist", "listens"}], "listens"}], "merges": [{"canonical", "listens", "variants": [{"artist", "listens"}]}]}`. Suggestions group the user's artists by a key that ignores case, accents, a leading "the", "&" against "and", punctuation, whitespace and a "feat." part. Nothing is merged without a request. |
| `POST` | `/merges` | Merges `{"canonical": "...", "variants": ["..."]}` and returns the same as `GET`. Variants that are canonical names of other merges take their own variants along. 422 for an empty name, no other spelling, or a canonical name that is itself merged into another. |
| `DELETE` | `/merges?canonical=...&variant=...` | Splits one variant off again, or every variant without `variant`. 404 when there is no such merge. |

### Imports (session-gated)

| Method | Path | Description |
|---|---|---|
| `POST` | `/imports?filename=...` | The file is the raw request body: Spotify's Extended streaming history (`Streaming_History_Audio_*.json`, or the zip Spotify sends, whose video history is left out), a ListenBrainz export (the zip with `listens/<year>/<month>.jsonl`, one JSONL file, or a JSON array), Apple Music's Play Activity as CSV, or a Tidal data export (JSON or CSV records, or a zip of them). The format is recognised from the records. Answers 202 with the import, which runs in the background. 413 above `TIDALWAVE_IMPORT_MAX_BYTES`, 422 for an empty body, 409 while another import of the user is pending or running. |
| `GET` | `/imports` | The user's imports, newest first: `id`, `filename`, `source`, `status` (`pending`, `running`, `done`, `failed`, `undone`), `error`, the counts `read`, `skipped`, `too_short`, `duplicates`, `added`, the span `first_played_at`/`last_played_at` of the added listens, and timestamps. An import that has not updated for ten minutes is marked failed. |
| `GET` | `/imports/{id}` | One import, for polling. |
| `DELETE` | `/imports/{id}` | Undoes an import: deletes the listens it added and marks it `undone`. 409 while it runs. |

A play counts when it meets the scrobbling rule: at least 30 seconds, and
half the track or four minutes when its length is known (from the file, or
from the durations cache). Spotify's `ts` is the end of a play,
so it is stored as `ts` minus `ms_played`. Podcasts, entries without a track
name and private sessions are skipped. A play of the same artist and track
within ten minutes of a listen the user already has, whether a scrobble or an
earlier import, counts as a duplicate;
each existing listen absorbs one play at most, and importing a file again
adds nothing. `listens.source` is `scrobble` for plays sent by a scrobbler,
`spotify`, `listenbrainz`, `apple_music` or `tidal` for imports, and `lastfm`
for listens that came from Last.fm before sign-in moved to Tidal.

### Shares (session-gated)

| Method | Path | Description |
|---|---|---|
| `POST` | `/shares` | Creates a share link. Optional JSON body: `label`, and a range as `range_from`/`range_to` (instants), `start`/`end` (local dates) or `range_key`. Without a range the share covers all time. |
| `GET` | `/shares` | Lists the user's active shares, newest first. |
| `DELETE` | `/shares/{token}` | Revokes a share owned by the authenticated user. |

### Public shared views (no auth required)

Every `/stats/...` endpoint above also exists as `/shared/{token}/...` and
returns the share owner's data, limited to the share's range. Range parameters
can narrow that range and never widen it. A revoked or unknown token is a 404.
`previous` in the summary is always `null` here, because the period before
lies outside the share. `/shared/{token}/now-playing` always returns `null`
for the same reason.

A share created with `range_key` (`rolling_7d`, `rolling_30d`, `rolling_90d`,
`rolling_365d`, `this_week`, `this_month`, `this_year`) stores the symbol
instead of two instants. Its range is resolved in the owner's timezone on every
request, so the link keeps showing the last 30 days or the current month. A
rolling range counts whole days: it starts at midnight and includes today.

Responses under `/shared/` carry `Access-Control-Allow-Origin: *`, so a page
on another origin can read a share. No other route sends CORS headers.

### Share pages (no auth required)

| Method | Path | Description |
|---|---|---|
| `GET` | `/s/{token}` and every path below it | The frontend's `index.html` with Open Graph tags for the share added to its head: the owner's name and the share's label as title, the range, listen count and top artist as description, and an album cover from the range as image. All of it is computed inside the share's range. The shell is fetched from `TIDALWAVE_FRONTEND_URL` and cached for a minute. A revoked or unknown token gets the unchanged shell with status 404. |

## Enrichment and backfills

All maintenance commands are subcommands of the single `tidalwave` binary (or `go run ./cmd/tidalwave <subcommand>` locally).

Enrichment looks up what listens still lack: track lengths, album covers, artist genres and album release years. MusicBrainz is asked first for all four, then Deezer for the lengths and covers MusicBrainz did not have. `TIDALWAVE_MUSICBRAINZ_BUDGET` and `TIDALWAVE_DEEZER_BUDGET` limit how many items one run looks up, and `0` turns a source off.

```bash
tidalwave enrich
```

This is intended to be run on a schedule, e.g. every 5 minutes via cron or the chart's Kubernetes CronJob `<release>-enrich`. It reads no listens from anywhere; it only fills in what scrobbles and imports have already stored.

For a backlog, run the same lookups without the per-run budgets. A budget of `0` still turns its source off.

```bash
tidalwave backfill-enrichment
```

Track lengths, for all users or for one:

```bash
tidalwave backfill-durations [<username>]
```

Album covers, for every album that has none yet:

```bash
tidalwave backfill-covers
```

Genre tags, for every artist that has none yet:

```bash
tidalwave backfill-tags
```

Release years, for every album that has not been asked for yet, at one request per second. MusicBrainz is asked with the album or track id that a listen carries, or that a cover lookup found. Albums with neither id stay without a year.

```bash
tidalwave backfill-years
```

Linking a profile to a Tidal account connects an existing profile to a Tidal user id, for a user who cannot do it from the "Connect Tidal" banner:

```bash
tidalwave link-tidal <username> <tidal-user-id>
```

For example `tidalwave link-tidal listener 42`. The username matches without regard to case. The command exits with an error for an unknown username, when the profile is already connected to a different Tidal account (unless `--replace` is given), and when the Tidal user id belongs to another profile that has data. A profile that holds the id and is empty (no listens, scrobble tokens, shares or imports) is deleted and gives it up. A user finds the Tidal user id on the page that asks a new account for its name, on the sign-in error page and in the account panel. In a cluster: `kubectl exec deploy/<release>-backend -- /tidalwave link-tidal <username> <tidal-user-id>`.

The weekly report posts one Discord embed per user with a saved webhook. It covers the last full ISO week (Monday to Sunday) in the user's timezone: listening time and listens with the change against the week before, the top artist, the top track and the artists first heard that week. A week without listens sends nothing. A failing webhook is logged and the run goes on with the next user; the command exits 0 either way. The message links to `TIDALWAVE_PUBLIC_BASE_URL`.

```bash
tidalwave weekly-report
```

The command is meant to run every hour. A run only posts for users whose local time is Monday, 08:00 or later, and who have not had the report for the week that has just ended; `users.weekly_report_week` holds the Monday of the last week a report went out for, and it is set once Discord has accepted the post. A failed post is tried again by the next run that Monday. So each user gets every week once, at the first run after 08:00 on their Monday, whatever their timezone. A user whose whole Monday passes without a run gets no report for that week. There is no report by mail, since tidalwave has no SMTP configuration.

All commands read configuration from the same `TIDALWAVE_*` environment variables as the server.

## Tests

Tests require a running PostgreSQL instance. Each Go package creates its own `tidalwave_test_<pkg>` database, runs Goose migrations once, and rolls back each test transaction. Point the suite at a PostgreSQL server with:

```bash
export TIDALWAVE_TEST_DATABASE_URL=postgresql://tidalwave:tidalwave@localhost:5432/tidalwave_test
```

Run the suite:

```bash
CGO_ENABLED=0 go test ./... -count=1
```
