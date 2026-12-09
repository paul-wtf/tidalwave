# Direct scrobbling and Last.fm-free enrichment: design

## Intent

Since 2026-12-01 Last.fm answers every read method except auth with error 33
("Pro Required") unless the owner of the API key pays for Last.fm Pro. tidalwave
reads everything through Last.fm, so it stopped working that day: the poller
gets no new listens, and track lengths, covers, genres and now playing are all
gone. Login still works (`auth.*` stays free; confirmed on 2026-12-09).

The owner does not want to buy Pro. Clients that scrobble in the ListenBrainz
format exist for both places Tidal is played: the TidaLuna client mod on the
desktop (official ListenBrainz plugin, configurable server) and Pano Scrobbler
on Android (custom ListenBrainz server, reads any app's media session). There is
no option on iOS; that stays out of reach.

This change makes tidalwave a ListenBrainz-compatible server for its own users
and moves enrichment (lengths, covers, genres) from Last.fm to MusicBrainz with
Deezer as fallback.

A second motivation is the "time listened" figure. On the production instance
about a third of all listens have no length, because Tidal scrobbles all
artists comma-joined ("Artist A, Artist B") and Last.fm knows no length for
nine in ten such tracks. Time listened sums known lengths only, so it shows
well under half of what Tidal's own year review reports.

Success:

- The owner points TidaLuna and Pano Scrobbler at tidalwave with a token, plays
  a track, and it appears in tidalwave with its length within seconds. Now
  playing shows the track while it plays.
- After the poller has worked through the backlog, most old listens without a
  length have one, and albums and artists first seen after 2026-12-01 have
  covers and genres.
- The overview says how many listens in the range have no known length.
- The poller no longer logs a stack trace for every Last.fm call every five
  minutes.

## Goals

1. ListenBrainz-compatible submission API under `/listenbrainz`, enough for
   TidaLuna's plugin and Pano Scrobbler: `POST /1/submit-listens` and
   `GET /1/validate-token`.
2. Personal scrobble tokens: create, list, revoke, in the frontend.
3. Now playing from `playing_now` submissions.
4. Track length taken from the submission.
5. Missing lengths, covers and genres resolved from MusicBrainz first, Deezer
   second; Last.fm still asked first while it answers.
6. Last.fm error 33 handled as "unavailable": no stack traces, no wasted calls.
7. The number of listens without a known length shown next to time listened.
8. Fix: MusicBrainz lookups follow redirects (merged MBIDs currently fail with
   301 and are retried forever).

## Non-goals

- iOS. No scrobbler there can see what Tidal plays.
- Folding "A, B" artist strings into "A". New listens from TidaLuna carry only
  the main artist; old Last.fm listens keep the joined string. The existing
  merge-spellings feature can fold them per user. Suggesting those merges is a
  possible follow-up, not part of this change.
- Estimating lengths that no source knows. They count as zero and are reported
  as unknown.
- Reading listens back out (`/1/user/<name>/listens`, stats, feedback, follows).
  Pano calls those only for its own screens; they may fail.
- Loves (`feedback/recording-feedback`).
- Replacing the Last.fm login.
- Removing the Last.fm poll. It keeps running and starts working again by itself
  if the key owner ever gets Pro or Last.fm exempts the app.

## Anti-goals

- A token that leaks in the database lets someone write listens. Tokens are
  stored hashed.
- Wrong lengths are worse than missing ones: a fallback match must be strict
  enough that a small artist's song never takes the length of an unrelated hit
that happens to rank first in a search.
- Enrichment must not starve: one slow source must not keep the others from
  making progress in a poll run, and the run must stay well under the five-minute
  poll interval (the CronJob has `concurrencyPolicy: Forbid`).

## Constraints

- Clients, as read from their sources on 2026-12-09:
  - TidaLuna ListenBrainz plugin
    (`Inrixia/luna-plugins/plugins/ListenBrainz`): `fetch(`${domain}/1/submit-listens`)`
    with `Authorization: Token <token>`, `listen_type` `single` or `playing_now`,
    `additional_info.duration` in seconds, plus `isrc`, `recording_mbid`,
    `origin_url`, `tracknumber`. Runs in the Tidal desktop renderer, so the
    request is cross-origin: CORS preflight must pass. The domain setting
    defaults to `https://api.listenbrainz.org` without a trailing slash.
  - Pano Scrobbler (`kawaiiDango/pano-scrobbler`, `api/listenbrainz/ListenBrainz.kt`):
    URL is `apiRoot + "1/" + path`, so the root must end in `/`. On login it
    calls `GET 1/validate-token` with `Authorization: token <token>` (lower
    case) and needs `user_name` in the answer. Submits `single`,
    `playing_now` (with `?return_msid=true`) and `import` (batches of cached
    offline scrobbles), `additional_info.duration_ms`, MBIDs, ISRC. Treats the
    submission as successful when the answer has `"status": "ok"`.
- ListenBrainz semantics to keep: `listened_at` is a Unix timestamp, required
  for `single` and `import`, absent for `playing_now`; `single` and
  `playing_now` carry exactly one listen; `import` carries at most 1000.
  `artist_name` and `track_name` are required.
- Production runs one backend replica, but now-playing state should survive a
  restart and not depend on that.
- MusicBrainz: 1 request per second per client, a meaningful User-Agent (the
  existing client already sends one). Deezer's public API needs no key and
  allows 50 requests per 5 seconds.
- Measured on 25 random production tracks without a length (2026-12-09):
  MusicBrainz recording search matched 11, about 9 correctly; Deezer search
  matched 14, about 11 correctly; together about 17.
- Existing stored data: `listens.source` is `lastfm` for polled listens and the
  import source otherwise. `source_summary` and the frontend treat everything
  that is not `lastfm` as imported.
- `track_durations` holds about a thousand rows with `duration_sec IS NULL` that
  mean "Last.fm has no length"; today such a row stops any further lookup for that track.

## Approaches considered

**Where listens come from.**

- *A: tidalwave accepts ListenBrainz submissions itself (picked).* No third party
  in the path, listens arrive immediately, the length comes with them. Costs
  token management and two endpoints.
- *B: users scrobble to listenbrainz.org and tidalwave polls its free API.*
  Slightly less code (a ListenBrainz parser exists for imports), but swaps one
  external dependency for another and adds a polling delay.

The owner picked A.

**Where missing lengths, covers and genres come from.**

- *MusicBrainz only.* Already integrated, open, has genres and covers (Cover Art
  Archive). Recovers roughly a third of missing lengths in the sample
  (niche electronic music, soundtracks, remixes); covers of small singles are
  often missing.
- *MusicBrainz first, Deezer as fallback (picked).* Recovers about two thirds of
  missing lengths and nearly all covers. Deezer has no usable artist genres, so
  genres stay MusicBrainz-only. A second external source whose open API could
  change.

The owner picked MusicBrainz plus Deezer, in one PR together with the
submission API.

## Design

### Submission API

Router at prefix `/listenbrainz`, outside the cookie session:

- `GET /listenbrainz/1/validate-token`: token from `Authorization: Token <t>`
  (scheme case-insensitive) or, as ListenBrainz also allows, `?token=<t>`.
  Valid: `200 {"code": 200, "message": "Token valid.", "valid": true,
  "user_name": "<lastfm username>"}`. Invalid or missing: `200 {"code": 200,
  "message": "Token invalid.", "valid": false}` (ListenBrainz answers 200 here
  too).
- `POST /listenbrainz/1/submit-listens`: token as above, `401 {"code": 401,
  "error": "..."}` when missing or invalid; payload errors `400 {"code": 400,
  "error": "<what is wrong>"}`; success `200 {"status": "ok"}`.
  - `single` / `import`: each listen becomes a row in `listens` with
    `source = "scrobble"`. Artist, album and track names go through the user's
    merge aliases exactly as in the Last.fm ingest and the importer (raw columns
    keep the submitted spelling). `listened_at` becomes `played_at` (UTC).
    `duration_ms` or `duration` (seconds) becomes `duration_sec` when it lies
    between 1 second and 3 hours. `additional_info.release_mbid` goes to
    `album_mbid`, `track_mbid` to `track_mbid`, the first of `artist_mbids` to
    `artist_mbid`.
  - Each stored listen records the token it came through
    (`listens.scrobble_token_id`, nullable, set to NULL when the token is
    deleted).
  - Duplicates: the unique constraint already drops exact repeats (client
    retries). Beyond that, a submitted listen is dropped when a listen of the
    same track (importer matching: `track_key`, `spelling_key`) lies within
    `DEDUP_WINDOW` and did *not* come through the same token, with each
    existing listen absorbing at most one submitted listen. So two clients
    reporting the same play (Pano on Windows reading Tidal's media session
    plus TidaLuna) count once, while a track played twice in a row through one
    client, or listed twice in one Pano `import` batch, counts twice.
    *(Builder's call after review.)*
  - A submitted length also fills the shared `track_durations` cache for the
    canonical (artist, track): inserted when absent, replacing a row whose
    length is unknown, never overwriting a known length. Older listens of the
    same track then get it on the next poll through the existing cache path.
  - Each successful submission sets the token's `last_used_at`. It does not
    touch `sync_state`: `last_played_at` there is the Last.fm poll's floor, and
    moving it would make a resumed poll skip plays that only reached Last.fm
    (iOS). *(Builder's call after review.)*
  - `playing_now`: stores the user's current track (see Now playing); nothing
    is written to `listens`. `?return_msid` is ignored.
- CORS on `/listenbrainz/*` only: any origin, methods `GET, POST, OPTIONS`,
  headers `Authorization, Content-Type`, no credentials. The rest of the API
  keeps its current same-origin behaviour.
- Both root spellings work: Pano needs `https://<host>/listenbrainz/`, TidaLuna
  `https://<host>/listenbrainz`; a doubled slash (`/listenbrainz//1/...`) from a
  root entered with trailing slash into TidaLuna must also reach the handlers.
- Request bodies stay under the ingress `proxy-body-size` already set for
  imports; an `import` of 1000 listens is far below it.
- Helm: `/listenbrainz` joins the ingress path list routed to the backend; the
  Vite dev proxy gets the same prefix.

### Tokens

New table `scrobble_tokens`: `id`, `user_id` (cascade delete), `label`
(optional, e.g. "PC", "Phone"), `token_hash` (SHA-256 hex, unique),
`created_at`, `last_used_at`. The token itself is a random UUID4 string, the
format ListenBrainz uses, shown exactly once in the create response.
A user may hold several tokens, one per device, each revocable.

Routes under the cookie session (`/auth/scrobble-tokens`, current user only):
list (label, created, last used, no secret), create (optional label, returns
the token once), delete.

Account deletion removes the tokens through the cascade. A user marked
`disconnected` (Last.fm session revoked) can still submit; the flag concerns
the Last.fm poll only.

### Frontend

A page "Scrobbling" (`/scrobbling`), linked from the user menu:

- The two server URLs to enter, each with a copy button: for Pano Scrobbler
  (`…/listenbrainz/`) and for TidaLuna (`…/listenbrainz`).
- Short setup steps for both: TidaLuna → plugin store → ListenBrainz → domain and
  token; Pano Scrobbler → accounts → Custom ListenBrainz → API root and token.
- Token list with label, created, last used, revoke; a form to create one; the
  new token shown once with a copy button and the note that it will not be
  shown again.

The "Time listened" tile on the overview (and wherever `durationStat` shows a
summary) shows, when some listens in range have no length, a sub-line like
"2,104 listens without a known length". `summary_stats` returns that count as
`unknown_duration_listens`. The existing "resolving durations…" state for
`seconds == 0` stays.

When the Last.fm poll is unavailable (error 33), `POST /auth/sync` answers with
`sync_status: "unavailable"` and the UI says that Last.fm no longer lets
tidalwave read listens and links to the Scrobbling page, instead of a generic
error.

### Now playing

New table `now_playing`: `user_id` (primary key, cascade), `artist`, `track`,
`album`, `started_at`, `expires_at`. A `playing_now` submission upserts the
row, names already mapped through the user's aliases. `expires_at` is
`started_at` plus the submitted length, or plus 10 minutes without one. A
`single` submission for the same track removes it.

`fetch_now_playing` returns the stored track while it has not expired, with the
cover looked up from `album_art` as today. Without one it falls back to the
current Last.fm request, which is skipped while Last.fm is known to be
unavailable (below). The response shape does not change, so the frontend and
share links keep working.

### Last.fm unavailable

Error 33 is a new `LastfmError` case meaning "this API key may not read".

- Poller: a user whose ingest hits 33 is reported as `"unavailable"`, logged
  once per run at warning level without a stack trace, not disconnected.
- Should Last.fm answer again, desktop and Android plays would arrive twice:
  through Tidal's own Last.fm scrobble and through TidaLuna or Pano. The Last.fm
  ingest therefore drops a scrobble when a `scrobble`-source listen of the same
  track lies within `DEDUP_WINDOW` (same matching and one-to-one rule as
  above). *(Builder's call after review.)*
- `fill_missing_durations`, `fill_missing_covers`, `fill_missing_artist_tags`:
  33 ends the Last.fm part of the run like a rate limit, and nothing is cached
  for the track, album or artist that hit it.
- Now playing and manual sync: after a 33 the process skips Last.fm reads for
  an hour, so open dashboards do not send a doomed request every 15 seconds.

### Enrichment: MusicBrainz, then Deezer

The poll run keeps its order: Last.fm ingest, Last.fm enrichment (while
available), commit, then the external sources. Each source has its own
per-run budget setting (the existing `musicbrainz_budget`, a new
`deezer_budget`) and its own rate limiting; the MusicBrainz client keeps its
1.1-second spacing. Each kind of lookup (lengths, covers, genres, years) gets a
share of the MusicBrainz budget so none starves the others. A rate-limit answer
from a source ends that source's part of the run. Every filler commits what it
found before the next one starts. The whole run stays within about two minutes
at default budgets.

Each lookup result is cached per (artist, track), (artist, album) or artist, and
the cache remembers which sources were already asked, so a source is asked at
most once per item and an item no source knows is not asked again. Failed
requests (network error, 5xx) record nothing and are retried on a later run.
Existing Last.fm "unknown" rows count as "Last.fm asked" and become eligible
for MusicBrainz and Deezer.

**Lengths.** For listens without `duration_sec` whose track has no known
length:

1. MusicBrainz recording search with the normalized title and the first
   artist. When a listen's `track_mbid` is present the release-track lookup may
   be used instead.
2. Deezer track search with the same terms.

A candidate is accepted only if

- its title equals ours after normalization: case-folded, accents removed,
  punctuation and whitespace collapsed, and parenthesised or bracketed
  `feat.`/`ft.`/`with`/`from` parts removed on both sides; remix, version, live
  and extended markers stay part of the title, so "Song!" matches "Song" but
  "Song" does not match "Song (Extended Mix)";
- one of its credited artists equals one of ours after the same normalization,
  where ours is the stored artist split on ", " and the raw artist split the
  same way;
- its length lies between 30 seconds and 3 hours;
- when the listen has an album, the candidate appears on a release (MusicBrainz:
  one of the recording's releases; Deezer: the result's album) whose title
  equals the listen's album after the same normalization, with edition markers
  such as "Deluxe", "Remastered" or "Expanded Edition" in brackets removed. A
  listen without an album and with several artists is accepted only from
  MusicBrainz, and only when every one of its artists is credited. *(Builder's
  call after review: the name rules alone pass a same-named artist, as in a
  sample case where the Deezer hit by a same-named artist sat on a DJ mix
  album.)*

Up to five candidates per source are checked in score order. Among accepted
MusicBrainz candidates, the most common length (rounded to the
second) wins; ties go to the highest search score. The length is written to
`track_durations` and then onto the listens as today.

**Covers.** For albums with no `album_art` row or one without `image_url`:

1. MusicBrainz release-group search (album title, first artist), accepted by
   the same title and artist rules; Cover Art Archive front image of the
   release group (`https://coverartarchive.org/release-group/<id>/front-250`).
   The release-group's release MBID is stored in `album_art.mbid` when none is
   there, which also lets the existing year lookup find the album.
2. Deezer album search, same rules; `cover_medium` (or the largest size the
   existing pages use).

Whether a Cover Art Archive image exists is checked before storing the URL
(a 404 there means "no cover" for that source).

**Genres.** For artists without an `artist_tags` row, or with an empty tag list
from Last.fm: MusicBrainz artist search by name, accepted on exact normalized
name match, with the highest score; genres from `inc=genres` (falling back to
`tags` if genres are empty). Their vote counts are scaled to 0–100 relative to
the strongest one, the scale Last.fm uses, before going through the existing
`pick_genres` filter. An artist with a comma-joined name is
looked up by its first artist. No Deezer step.

**Years.** Unchanged, apart from benefiting from the MBIDs above and the
redirect fix.

**MusicBrainz client.** `_get` stops forcing `inc=release-groups` on every
request (each call passes what it needs) and follows redirects, which fixes the
301 failures on merged releases. Search calls use the `query` parameter with
Lucene escaping of user-supplied text.

**Deezer client.** New, minimal: track search and album search on
`https://api.deezer.com`, base URL configurable like MusicBrainz's, with a
spacing that stays under 50 requests per 5 seconds. Its quota error (`code 4`
in the JSON body) counts as rate limiting.

**Backfill.** A CLI entry `tidalwave-backfill-enrichment` runs the same fillers
without budgets, for working off the existing backlog in one go instead of
across many poll runs.

### Source summary

`scrobble` is a live source like `lastfm`. `source_summary` and the frontend
stop treating every non-`lastfm` source as imported; "imported before Last.fm"
becomes "imported before the first live listen". `ListenSource` in backend and
frontend gains `scrobble`, labelled "Scrobbler" in the UI.

### Migration

One Alembic revision: `scrobble_tokens`, `now_playing`,
`listens.scrobble_token_id`, and whatever the "which sources were asked"
bookkeeping needs on `track_durations`, `album_art` and `artist_tags`. Existing
NULL-length rows in `track_durations`, `album_art` rows without `image_url` and
`artist_tags` rows with an empty list are marked as asked of Last.fm only.

## Left to the builder

- Exact shape of the "sources asked" bookkeeping (columns or a separate
  table), as long as the rules above hold.
- Budget split between lookup kinds and default values, within the two-minute
  run limit.
- Whether `track_mbid` lookups are worth using for lengths.
- Copy, layout and placement on the Scrobbling page, following the existing
  pages (glass cards, the user menu's style for small forms).
- Where in the overview the unknown-length line goes besides the tile.

## Testing

- API: validate-token with both header spellings and the query parameter;
  submit `single`, `import`, `playing_now`; rejected payloads; wrong token;
  CORS preflight; the doubled-slash path; alias mapping; duplicate drop within
  the window; the cache fill rule for submitted lengths.
- Matching: fixtures shaped like the false positives seen in the sample (a
  search whose top hit is an unrelated track by another artist, a same-named
  artist on a DJ mix album, an extended mix) must be rejected, the matching
  cases accepted. The repository is public, so fixtures use invented names and
  hand-written responses in the shape of the real APIs; nothing from a user's
  listening history goes into the repository. The builder also evaluates the
  final rules against a fresh sample drawn read-only from production, run
  locally and not committed, and reports only the recovery rate in the PR.
- Fillers: source order, "asked" bookkeeping, rate limit ending one source but
  not the next, budgets.
- Last.fm 33: poller status, no disconnect, fillers stop, now-playing skip.
- On the real system: TidaLuna and Pano Scrobbler submit to the deployed
  instance, the listen appears with a length, now playing shows it; one poll run
  after deploy logs no stack trace and resolves lengths from MusicBrainz and
  Deezer.
