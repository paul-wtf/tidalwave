# Sign in with Tidal, Last.fm removed

## Why

Since 2026-12-01 Last.fm answers every API read except `auth.*` with error 33
("Pro Required") unless the owner of the API key pays for Last.fm Pro. tidalwave
lost its only listening source that day. Release 0.5.0 added a
ListenBrainz-compatible endpoint (`/listenbrainz`) that TidaLuna and Pano
Scrobbler post to, and since then plays arrive without Last.fm. Last.fm is left
doing one thing, sign-in, while the code, the UI, the landing page and the
README still describe tidalwave as a Last.fm client.

This change removes Last.fm from the project entirely and signs people in with
their Tidal account instead.

## Goals

- Sign-in through Tidal's OAuth 2.1 authorization code flow with PKCE.
- No Last.fm code, configuration, secrets or wording left, apart from the
  historical source label of listens that came from Last.fm.
- Existing profiles keep their name, listens, shares, tokens and settings and
  get attached to a Tidal account once.
- Landing page, README, architecture diagram and chart metadata describe what
  tidalwave is now: scrobblers send plays to `/listenbrainz`, sign-in is Tidal.

## Non-goals

- Reading anything from Tidal beyond the identity. Tidal's API has no listening
  history; plays keep coming from scrobblers and imports.
- Storing Tidal access or refresh tokens.
- Filling the gap of plays that reached no source (that is what the existing
  Tidal data export import is for).
- A second sign-in method. Authentik/OIDC was the fallback had Tidal refused
  third-party sign-in; it did not (verified 2026-12-12 with a registered app,
  scope `user.read`).

## Anti-goals

- An email address shown anywhere public. Tidal's `username` attribute is the
  account's email address.
- A new Tidal login silently taking over an existing profile because a name or
  email matches.
- Existing users locked out by the switch.

## Approaches considered

1. **One PR, one release (chosen).** Tidal sign-in, the migration, the removal
   of Last.fm and the documentation land together. Existing profiles attach
   their Tidal account after the deploy through the session they already have,
   with an admin command as fallback. Least overhead; the only risk is the
   attach step, which has the fallback.
2. Two releases: Tidal sign-in and attaching next to Last.fm sign-in first,
   Last.fm removed in a second release. Safer for the move, but a second PR and
   release buys little when the fallback exists.

## Tidal sign-in

- `GET /auth/login` redirects to `https://login.tidal.com/authorize` with
  `response_type=code`, the client id, `redirect_uri =
  <public_base_url>/auth/tidal/callback`, `scope=user.read`,
  `code_challenge_method=S256`, a fresh PKCE challenge and a random `state`.
  The verifier, the state and the intent (sign in, or attach to the current
  profile) travel in a short-lived signed cookie (10 minutes), set on the
  redirect and cleared in the callback.
- `GET /auth/tidal/callback` checks `state` against the cookie, exchanges the
  code at `https://auth.tidal.com/v1/oauth2/token` (form post with
  `grant_type=authorization_code`, client id, client secret, code,
  redirect URI and verifier), then reads
  `GET https://openapi.tidal.com/v2/users/me` (`Accept:
  application/vnd.api+json`). From the answer it uses `data.id` (the Tidal user
  id), `attributes.email`, `attributes.emailVerified` and
  `attributes.firstName`. The access token is discarded afterwards.
- A denied consent (`error=` in the callback), a state mismatch, a failed
  exchange or a failed `users/me` ends on the landing page with a short
  message, never on a stack trace or a bare JSON error.
- Configuration: `TIDALWAVE_TIDAL_CLIENT_ID` and `TIDALWAVE_TIDAL_CLIENT_SECRET`
  replace the Last.fm key and secret; the Helm chart's `secrets` block and
  Secret template follow. The app is registered at developer.tidal.com with the
  redirect URI above and the scope `user.read` enabled; the README says so.

## Profiles

- A profile is keyed by the Tidal user id (`users.tidal_user_id`, unique,
  nullable only for profiles not yet attached).
- Its public name is `users.username` (renamed from `lastfm_username`, values
  kept). Rules: 2 to 30 characters from `A-Z a-z 0-9 _ . -`, unique without
  regard to case.
- **First sign-in with an unknown Tidal id:** registration rules apply (below).
  If allowed, the user lands on a "choose your name" page prefilled with the
  Tidal first name reduced to the allowed characters. The profile is created
  when the name is submitted; until then the Tidal id waits in a short-lived
  signed cookie. A taken or invalid name is answered on the page.
- **Renaming:** the user menu (where timezone and webhook live) lets a user
  change the name under the same rules. Share links are token based and keep
  working; places that print the name show the new one.
- **Known Tidal id:** signs straight into its profile.
- Everything that showed `lastfm_username` shows `username`: `/auth/me`, the
  admin list, compare, share page titles, weekly reports, export file names and
  the `user_name` that `/listenbrainz/1/validate-token` returns.

## Registration

- `registration_mode` stays `open` or `allowlist`.
- The allowlist holds email addresses instead of Last.fm names, both in
  `TIDALWAVE_REGISTRATION_ALLOWLIST` and in the admin-managed table. Matching
  ignores case. Only a Tidal account with `emailVerified: true` can match.
- The email is used for this check only and is not stored.
- Entries in `TIDALWAVE_REGISTRATION_ALLOWLIST` that are not email addresses
  (Last.fm names left over from before the upgrade) are ignored: the backend
  logs one warning per ignored entry at startup and the admin page lists them as
  "ignored, not an email address". Startup does not fail over them (builder's
  call, 2026-12-12). The release notes ask operators to replace them.
- The admin page adds entries by email address (validated as one) instead of
  checking a Last.fm name.
- Admins are unaffected by the allowlist as before.

## Attaching existing profiles

- A signed-in profile without `tidal_user_id` sees a banner: "Connect your Tidal
  account to keep signing in." Its button starts the same flow with the attach
  intent. The callback attaches the Tidal id to the current profile, unless that
  id already belongs to another profile, which is refused with a message.
- The session cookie only carries the internal user id, so sessions issued
  before the switch stay valid and can attach.
- Fallback for a lost session: `tidalwave-link-tidal <username> <tidal-user-id>`
  (admin, via `kubectl exec`).
- The session cookie is a browser-session cookie, so many existing users will
  sign in from a fresh browser or a second device before attaching (builder's
  call, 2026-12-12):
  - The "choose your name" page says, above the form: "Already used tidalwave
    before signing in with Tidal? Open it in the browser you used then and
    connect your Tidal account from there, or ask the admin." Creating a new
    profile stays possible.
  - The registration-denied page and the user menu show the user's Tidal user
    id, so it can be handed to an admin for the command above.
  - Attaching (from a session) and `tidalwave-link-tidal` may take a Tidal id
    away from another profile only if that profile is empty: no listens, no
    scrobble tokens, no shares, no imports. The empty profile is deleted in the
    same transaction. A Tidal id on a profile with data is refused as before.
- Nothing attaches by matching name or email.

## Removed

- The `tidalwave/lastfm` package (client, signing, availability), the Last.fm
  ingest (poller ingest, history backfill, `tidalwave-poll`, `tidalwave-backfill`),
  manual sync (`POST /auth/sync`, the sync button and "Synced …" in the user
  menu, the sync state shown in admin), the "disconnected" state and the
  reconnect banner, Now playing from Last.fm (stored scrobbler Now playing
  stays), the Last.fm lookup sources for lengths, covers and genres, the Last.fm
  availability skipping, and the `sync_state` bookkeeping that only the poller
  used.
- Database: `users.lastfm_session_key`, `users.disconnected`, and whatever sync
  state table only the poller wrote.

## Kept

- Listens whose `source` is `lastfm` keep it; the history filter keeps a
  "Last.fm" option for them. Genres, covers and lengths that came from Last.fm
  stay.
- `sources_asked` may contain `lastfm` on old rows; it is ignored.
- Imports keep recognising plays that already exist as live listens; "live"
  means `lastfm` (historical) or `scrobble`. The API fields named after Last.fm
  (`imported_before_lastfm`, `lastfm_first`) get neutral names, with the
  frontend following.

## Enrichment job

The poller CronJob also filled in lengths, covers, genres and release years, and
scrobbled plays still need that. It stays as `tidalwave-enrich` (CronJob
`<release>-enrich`, every 5 minutes) with the MusicBrainz → Deezer chain and the
existing budgets. The Helm values block is renamed from `poller` to
`enrichment` (same keys: `enabled`, `schedule`, `musicbrainzBudget`,
`deezerBudget`, the URLs); `tidalwave-backfill-enrichment` and the per-kind
backfills stay.

## Database migration

One Alembic revision:
- rename `users.lastfm_username` to `username`, add `tidal_user_id` (text,
  unique, nullable), drop `lastfm_session_key` and `disconnected`;
- allowlist table: the name column becomes `email`; existing entries are
  deleted, since no email is known for a Last.fm name (release notes say the
  allowlist has to be refilled);
- drop the poller's sync state.
Downgrade restores the columns (session keys empty, entries gone).

## Wording

- Landing page: Tidal sign-in, no "via Last.fm"; one sentence on how plays get
  in (TidaLuna on desktop, Pano Scrobbler on Android, imports for the past).
- Every UI text that names Last.fm as a live source is reworded: the Scrobbling
  page intro, Genres notes, the Spellings intro, the import page, the dashboard
  source note, the invite hint in the app layout, `afterLogin`, Now playing.
- README: intro, features, architecture diagram, configuration table, Secret
  keys, the Tidal app registration, the attach step for existing installs and
  the allowlist change.
- Chart description and keywords drop Last.fm.

## Left to the builder

- How the pending sign-in and PKCE cookies are encoded (the existing session
  codec is a fit), and their exact names.
- The shape of the Tidal client module and its tests (respx, like the
  MusicBrainz and Deezer clients).
- Splitting the removal into commits.
