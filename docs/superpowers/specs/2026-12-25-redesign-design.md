# Redesign: frame navigation, time strip and data-drawn page heads

Date: 2026-12-25
Status: approved

Implementation plans, one per stage, are in `docs/superpowers/plans/`:
`2026-12-25-redesign-1-frame.md`, `-2-overview.md`, `-3-insights.md` and
`-4-detail-and-lists.md`.

## Why

The current design is liked and the Catppuccin "zen" theme stays. Two things
are missing: a moment that impresses, and overview.

What the current frontend does, and where it falls short:

- Overview shows 13 cards of equal weight, so nothing leads.
- Insights is ten sections stacked in one column.
- The section navigation folds into a dropdown below 1500 px.
- The time range, which drives every number in the app, is a small `<select>`
  in the header.
- Overview has three trend charts that look almost the same.
- Covers are 32 px in most places.
- Import, Scrobbling, Spellings and Share links are only reachable through the
  user menu.

The redesign rests on three ideas:

1. The frame carries navigation and time. The left edge of the zen frame
   becomes a rail with all sections. The bottom edge becomes a strip of the
   whole listening history with a draggable window.
2. Every page opens with a head drawn from data: a ridgeline of the page's
   subject over the selected range. Overview gets the large version with a
   moon over the busiest day and one very large number.
3. Content below the head has no cards. Sections are separated by space and
   headings, and album covers supply the colour.

## Mockups

Clickable mockups are in `docs/superpowers/specs/2026-12-25-redesign-mockups/`:

- `pages.html`: Overview, Insights and an artist page inside the new frame.
- `strip-and-phone.html`: the time strip over several years of history, and
  the phone layout.

Open them from a `file://` URL. The font loads from
`frontend/node_modules`, so run `pnpm install` in `frontend/` first; without
it the browser falls back to another monospace font. Cover art is replaced by
generated placeholders because the repository is public.

The mockups are throwaway code. Use them for sizes, colours, spacing and
behaviour, not for structure. Where this document and a mockup disagree, this
document wins. Known differences:

| Mockup | App |
| --- | --- |
| The page scrolls inside an inner box | The document scrolls, as today |
| Ridges are bucketed into N-day blocks | Buckets are day, week or month (see "Buckets") |
| The hover tooltip on the hero names an artist per day | Date and value only; the API has no per-day top artist |
| The chip next to the metric switch says "Share" | It says "Stat card" and opens the existing stat card dialog |
| Rhythm lists the current streak | Not on Overview; the streak is in the Insights head |
| "On this day" in the Insights head shows a cover | Text only; the endpoint returns no image |
| Insights and artist content is static | Everything follows the selected range |
| The hero redraws while the window is dragged | Pages reload once, when the window is released |

## Goals

- At 1440×900, Overview answers "how much, when, what" without scrolling: the
  number, one sentence, the ridge, and the top of the album wall.
- The selected time range is visible on every page and can be changed by
  dragging.
- On desktop every section is one click away, without a dropdown. Import,
  Scrobbling, Spellings and Share links are visible in the rail.
- Mauve is the only accent of the interface and of every chart with a single
  series. The light blue (sky) on the listening clock goes. Charts that
  compare several series keep their palettes: "Taste over time", the artist
  race, and you against your partner in Compare.
- Phone, the Latte theme and shared views (`/s/[token]`) work after every
  stage.

## Non-goals

- New statistics or new endpoints. The backend changes in three small places,
  listed under "Backend changes".
- New layouts for the bodies of Year, Compare, History, Import, Scrobbling,
  Spellings, Admin and the landing page. They move into the new frame and get
  a title head; their content stays as it is.
- A redesign of the stat card dialog, the collage dialog or the artist race.
- Tinting a page by the cover of the track that is playing.

## Anti-goals

These would make the redesign a failure even if it looked like the mockups:

- A stage that leaves any page unusable on a phone, in Latte or in a shared
  view.
- A time strip that shows a different range than the one the requests use.
- Losing something users can do today. The list is under "Kept functions".
- A second accent colour, decorative borders, pill shapes, or gradients
  outside the page heads.

## Constraints

- Frontend only: SvelteKit with Svelte 5 runes, the token file
  `frontend/src/lib/theme/tokens.css`, hand-written SVG. No new dependencies.
- JetBrains Mono everywhere, radii from the tokens (8, 10, 16 px).
- Unit tests with vitest next to the components, end-to-end tests with
  Playwright in `frontend/tests/e2e`.
- `prefers-reduced-motion` turns off every transition this design adds.
- The repository is public. Fixtures and screenshots contain no real cover
  art.

## Approaches

Three ways to deliver this were considered.

1. **Frame first, then page by page (chosen).** Stage 1 replaces the shell for
   every page. The old page bodies keep working inside it. Overview, Insights
   and the detail and list pages follow as separate pull requests. Each stage
   can be used on its own. The price is a mixed look between stages: a new
   shell around old cards.
2. **One branch, one release.** Nobody sees an intermediate state. The price
   is one very large review and no use with real data until everything is
   done.
3. **A second interface behind a switch.** Old and new exist side by side.
   The price is two layouts to maintain and test, plus a removal step at the
   end. That is too much for an app with a handful of users.

Approach 1 was chosen because the time strip is the riskiest part. It changes
how the whole app selects its range, and mock data hides the cases that are
real in production: days without music, long names, missing covers. With the
frame first, these show up early and on familiar pages.

## Design

### Frame

The zen frame today is a fixed mantle border around the viewport with concave
corners, drawn in `routes/+layout.svelte`. Its top edge is replaced by the
header bar through `--viewport-top`. The redesign keeps that mechanism and
adds two more edges.

Desktop, 900 px and wider:

- New tokens `--rail-w: 206px` and `--strip-h: 96px`.
- The frame border is `--frame` (10 px) at the top and right, `--rail-w` on
  the left and `--strip-h` at the bottom. The four concave corners sit at the
  corners of the content area.
- The rail and the time strip are fixed elements on top of those borders, on
  mantle, above the frame's z-index.
- There is no top bar. The document scrolls as it does today.

Phone, below 900 px:

- A top bar of 54 px replaces the rail: brand, a "Search" chip, and a chip
  with the name of the current section.
- Tapping the section chip opens a sheet over the content with everything the
  rail holds: search field, sections, "your data", user name, log out, theme
  toggle. Tapping it again, choosing a link or pressing Escape closes it.
- The time strip sits at the bottom, 112 px high when open. It folds to one
  row of 44 px (presets and dates) when the page is scrolled down, and opens
  again on scroll up or on tap.
- The frame is 6 px on the left and right.

Content ground:

- New token `--ground`. App pages sit on this opaque colour inside the frame.
- The wallpaper with the static hills stays for the landing page and other
  signed-out states. `TrendWave` is removed; the page heads take over its job.

Wide screens: ridges span the full width of the content area. Text in the
heads and the page bodies align to a centred column of at most 1240 px.

#### Rail

From top to bottom:

1. Brand, linking to `/`.
2. Search field. The existing `/` shortcut focuses it. Results open to the
   right of the rail.
3. Sections: Overview, Artists, Tracks, Albums, Insights, Year, Compare,
   History, and Admin for admins. The current section has a `--surface0`
   background and a mauve marker.
4. Under Insights, while on that page: Time, Taste, Marks. They scroll to the
   chapters (stage 3).
5. Group "your data": Import, Scrobbling, Spellings, Share links. The last one
   opens the existing share manager.
6. Foot: user name and theme toggle. The user name opens the account panel,
   which is today's user menu without its navigation links: rename, timezone,
   export, weekly report, log out, delete account.

Shared views show: brand, search, the share's sections (Overview, Artists,
Tracks, Albums, Insights, History, latest year), and the theme toggle. No
"your data", no account.

`Header`, `Nav` and the `compactHeader` store are removed once nothing uses
them.

### Time strip

Two terms: the **selection** is the range the app queries. The **view** is the
part of history the strip currently shows.

Layout, left to right: presets (7d, 30d, 90d, 1y, all), the track, the
readout. The track has two rows:

- **History row**, 18 px: the whole history as a faint area, with a year label
  at each January 1 and at the start. A bracket marks the view. A faint funnel
  connects the bracket to the full width of the strip below. When the view is
  the whole history, the row and the funnel are hidden, because they would
  repeat the strip. Their space stays empty, so the strip does not move.
- **Strip**, 56 px: the view as an area chart with date labels underneath, and
  the window that marks the selection. Labels: the 1st and 15th for views up
  to 120 days, months up to 400 days, quarters up to 1200 days, years beyond.
  Year labels are brighter than the rest.

Data: `history('day')` without range parameters, loaded once when the shell
mounts and again after an import finishes. Days without listens are filled
with zero. Both rows share one vertical scale, the maximum of the smoothed
daily series, so quiet years look quiet.

View rules:

- View length is twelve times the selection, at least 84 days, at most the
  whole history. So 7d shows twelve weeks, 30d a year, 90d three years, and
  1y and all show everything.
- When the view length changes, the view centres on the selection and is
  clamped to the history.
- Otherwise the view moves only as far as needed to keep the selection inside.

Interactions:

- Drag the window: the selection moves by whole days and keeps its length.
  Holding the pointer within 18 px of either end pans the view.
- Click in the strip: the selection centres on that day.
- Click or drag in the history row: the selection and the view jump there.
- Preset: the selection keeps its end date and takes the new length, clamped
  to the history.
- Keyboard: the window is focusable. Left and Right move it one day, with
  Shift by its own length. Home and End go to the ends of history. It has
  `role="slider"` and an `aria-valuetext` such as "Nov 26 to Dec 25, 30 days".
- Click on the readout: a popover with "Last 24 hours", the six calendar
  ranges and a custom from/to. This is today's `RangeSelector` logic in a new
  place.

Commit timing: while the window moves, only the strip and the readout update.
The selection is written to the range store when the pointer is released, and
250 ms after the last key press. Pages reload once.

Rolling ranges become whole days. Today "Last 30 days" means the last 720
hours, which touches 31 calendar days. A strip that works in days cannot show
that honestly. From stage 1 on, "Last N days" is today plus the N−1 days
before it, in the user's timezone. `toParams` sends this as a `start` date
without an end. "Last 24 hours" stays a span of hours. The comparison with
the previous period keeps working as it does for other ranges with a start
and no end: the backend compares against the span of the same length before
it.

Mapping to the range store (`stores/range.ts`):

- `RollingKey` gains `'90d'`.
- A preset pressed while the selection ends today is stored as
  `{ kind: 'rolling', key }`, also when the history is shorter than the
  preset. The window is then drawn as far as the history goes. A rolling
  range keeps following the present, and share links can follow it.
- A selection dragged so that it ends today and is 7, 30, 90 or 365 days long
  is stored the same way.
- "all" is `{ kind: 'rolling', key: 'all' }`. The window covers the history.
- Any other selection made on the strip is `{ kind: 'custom', from, to }`.
  A preset pressed while the selection lies in the past keeps the end date
  and gives a custom range of the new length.
- Calendar ranges and "Last 24 hours" come from the popover and are stored as
  today. The strip draws them as a window from their first to their last day,
  and no preset is pressed.
- The stored value stays in `localStorage` under the existing key.

Readout: the first line is the date span, with years when it is not the
current year ("Nov 26 – Dec 25", "Oct 27, 2024 – Jan 24, 2025"). The second
line is the range label for rolling and calendar ranges ("Last 30 days", "This
month") and "N days selected" for custom ones. For "all" it reads "All time"
and "since May 27, 2021".

Share links: `MOVING` in `range.ts` gains `rolling_90d`. The backend side is
under "Backend changes".

Shared views: the history is the share's scope (`scope()` gives floor and
ceiling). The selection is `sharedRange`, or the whole scope when that is
empty. Dragging sets `sharedRange`. Presets longer than the scope are hidden,
and "all" clears `sharedRange`. The readout popover offers only from/to,
clamped to the scope. This replaces today's "Filter range" button.

The first and last day of the scope come from the floor and ceiling instants
read in the timezone that `scope()` returns, with the ceiling exclusive.
Today's shared layout cuts the UTC timestamps to a date, which can be a day
off; the strip must not copy that.

Every shared page follows the narrowed range. Today the shared artist, album,
track and genre pages, the artist race and the search ignore `sharedRange`.
With the strip on every shared page that would break the rule that the strip
shows what the requests use, so stage 1 fixes it.

Range changes arrive more often with a strip than with a `<select>`. Every
load that depends on the range discards a response that is older than the
latest request. `loadDetail` already does this for the detail pages; Overview
and the list pages get the same guard in stage 1.

Empty history: the strip shows a flat line, the presets are disabled, and the
readout says "No listens yet".

### Buckets

`bucketFor` in `range.ts` gets a third tier: days for ranges up to 92 days,
weeks up to 644 days, months beyond. Every ridge uses this bucket. The
day/week/month switch on the trend charts goes away with those charts. The
switch on "Taste over time" stays.

Weekly and monthly buckets at the ends of a range can be partial and dip. The
builder may trim them if that looks wrong with real data.

Ranges of one or two days ("Last 24 hours", "This week" on a Monday, a custom
day) have too few buckets for a ridge. For these, every ridge is drawn from
`clock()` instead: 24 values, one per hour of the day, always in listens. On
Overview the moon then marks the "busiest hour", there are no previous
periods behind the ridge, and the metric switch changes only the number.

### Page head

One component draws the head of every page. It takes:

- an eyebrow, lower case, such as "artist · nov 26 – dec 25"
- a title or a big statement
- a sentence, with the values that matter in mauve
- a meta line
- an optional image on the left and an optional block on the right
- an optional series for the ridge
- an optional slot for tools

The ridge is a 2 px mauve line with the area below filled in `--ground`, on a
vertical gradient from `--hero-top` to `--hero-bottom`. In the small head the
ridge swings 84 px above a floor 16 px over the bottom edge. Heads without a
series have no gradient and no fixed height.

### Overview

Hero, 452 px high on desktop. Sizes below are for a content width of 1224 px
and scale with it.

- **Ridges.** Front: the selected range in the selected metric, floor at
  424 px, swing 252 px, not smoothed. Behind it the two previous periods of
  the same length, lower and smoothed (floor 398 and 362, swing 190 and 140),
  in `--ridge-1` and `--ridge-2`. All three share the scale of the larger of
  the current and the previous period. The nearer one is labelled "previous 30
  days" when the label fits below the headline.
- **Previous periods.** They follow `PreviousRange` in
  `internal/stats/scope.go`, so the ridges match the delta in the meta line.
  For rolling and custom ranges they are the two spans of equal length
  directly before the selection. For calendar ranges they are the same span
  shifted back by one and by two calendar units. A unit still in progress
  compares its elapsed part only: on the 5th, "This month" shows five days in
  front of the first five days of the two months before. "All time" has
  none. They come from `metricsOverTime` with explicit bounds. The delta
  keeps coming from `summary(…, compare)`.
- **Moon.** A mauve disc of 22 px radius with a halo of 54 px at 7 % opacity,
  70 px above the highest bucket. Next to it the date and "busiest day · 103
  songs". For weekly or monthly buckets it says "busiest week" or "busiest
  month" with the span.
- **Number.** The total of the selected metric at 128 px, weight 800, tabular
  figures, with its unit at 21 px.
- **Sentence.** "Mostly Saturdays, around 8 pm. Mostly Daft Punk." The weekday
  is the largest value of `weekday`, the hour the peak of `clock`, the artist
  the first of `topArtists`. A clause without data is left out. With no
  listens the sentence is "Nothing played in this range.", the ridge is flat
  and there is no moon.
- **Meta line.** The two metrics that are not selected, the album count, and
  the change against the previous period for the selected metric ("+7 % vs.
  previous" in green, or red when negative). The note about listens without a
  known duration and the import note stay, in dim text below.
- **Now playing.** The existing component, shown as one line with a 34 px
  cover.
- **Tools.** A switch for songs, time and artists, and a "Stat card" chip.
- **Side.** The headline block sits on the side where the ridge is low: on the
  right when the peak is in the left half, otherwise on the left. The tools
  take the other side. The side changes only when new data arrives.
- **Hover.** A hairline and a dot follow the pointer along the front ridge.
  A tooltip shows the bucket's date and value.
- **Loading.** The previous ridge stays, dimmed, until the new data arrives.

Body, on `--ground`, without cards:

1. **Top albums** as a wall of ten covers on a grid of six columns of 118 px
   with 6 px gaps. Number 1 covers 3×3 cells, numbers 2 and 3 cover 2×2 each,
   the rest one cell each. The grid areas are in the mockup. Large tiles show
   name, artist and plays over a scrim; small ones show them on hover and
   focus. Each tile shows its rank and links to the album. With fewer than ten
   albums the remaining cells stay empty. Next to the wall are **Top artists**
   and **Top tracks**: five rows each, with rank, a 30 px cover, the name, a
   bar and the count. Track covers need the backend change described under
   "Backend changes".
2. **Rhythm**: the listening clock in mauve, the weekday bars, and three
   facts: peak hour, busiest weekday, and the quietest three-hour stretch.
3. **Recent**: the last twelve listens as a row of covers with track name and
   relative time, linking to History.

Overview requests ten top albums instead of five.

Phone: number (84 px), sentence and meta line are stacked above the ridge,
which is 180 px high and has one previous period behind it. The wall has three
columns with number 1 at 2×2. The lists span the width. Recent scrolls
sideways.

### Insights

Head, 350 px with a ridge of all listens:

- Big statement: the current streak, "12 days in a row". Without a current
  streak it is the longest streak, with "longest streak" as its unit.
- Sentence: longest streak and busiest day, from `records`.
- Meta line: listens left until the next milestone (not in shared views), and
  the longest session.
- Right block: "on this day" with the most recent year that has listens: year,
  count and top track. It links to the full list in the Time chapter. Hidden
  when there is none.

Three chapters, each with a 30 px heading and a short subtitle:

- **Time** ("when you listen"): the heatmap, the weekday-by-hour grid,
  sessions (count, average length, tracks per session, usual opener, repeat
  streaks), and "On this day" with every earlier year and its top tracks, as
  today.
- **Taste** ("what you listen to"): genres with their sort switch, release
  decades, taste over time, and discoveries. Discoveries show new artists as
  portraits with the date first heard, the new tracks as a list with their
  links (five rows, the rest behind "show all"), rediscoveries, and the
  monthly discovery rate that sits in the habits section today. For "all
  time" the existing hint stays.
- **Marks** ("what you reached"): milestones as a progress bar with the
  reached ones marked and the latest one named, and albums played through.

Heatmap: it always shows the 365 days that end with the selection, and the
page requests it with explicit bounds for that. Cells inside the selection
are at full strength, the others at 55 %. For selections longer than a year
every cell is at full strength. This matches what the backend returns today
for long ranges (`heatmapWindow` falls back to the last 365 days).

Every existing Insights component keeps its data and its links. What changes
is the order, the grouping and the removal of the card around each. The
mockup shows fewer blocks than the page has; the lists above are complete.

### Detail and list pages

Artist, album, track and genre pages use the page head at 372 px:

- Image at 136 px (none for genres), eyebrow, and the name at 84 px. Long
  names shrink and wrap to at most two lines.
- Sentence: "409 plays, 1d 2h listened. Number 1 in this range." The rank
  clause is for artists only.
- Tags (artists), then first and last heard, then the platform links. Tags
  use the 8 px radius from the tokens; today's `.tag-pill` with its 999 px
  radius goes.
- Ridge: this subject's listens over the selected range, from
  `metricsOverTime` with the matching filter.
- The existing tint from the cover (`coverColor.ts`) stays and applies to the
  accent inside the head, including the ridge line.

The body follows the Overview pattern: lists without cards, a featured tile
for the top album, Rhythm, and Recent as a row of covers. Each page keeps the
content it has today.

List pages (Artists, Tracks, Albums) use a head with the section name as
title, a sentence such as "95 artists in this range. Most played: Daft Punk.",
and the ridge of all listens. The existing controls (List or Race, Listens or
Time, Collage) move into the head's tool slot. Rows get 44 px covers.

Year, Compare, History, Import, Scrobbling, Spellings and Admin get a head
with eyebrow and title only.

### Theme

New tokens:

| Token | Mocha | Latte (proposed) |
| --- | --- | --- |
| `--ground` | `#0d0d15` | `#eff1f5` |
| `--hero-top` | `#11111b` | `#dce0e8` |
| `--hero-bottom` | `#161626` | `#e6e9ef` |
| `--ridge-1` (nearer) | `#1b2031` | `#d3d8e2` |
| `--ridge-2` (farther) | `#21263c` | `#c9cfdc` |
| `--rail-w` | `206px` | same |
| `--strip-h` | `96px` | same |

Latte was not mocked. The values above keep the structure: a darker sky,
ridges in the hill tones, and the front ridge in the ground colour. They need
a look in the pull request of stage 1.

The listening clock uses `--accent` instead of `--accent-cyan`. The comments
in `tokens.css` and `ListeningClock.svelte` that reserve sky for the clock are
removed. The token stays, because Compare uses it for the partner and "Taste
over time" uses it as one of seven series colours. The mockup draws "Taste
over time" in three shades of mauve; that does not work for seven series, so
the chart keeps its palette.

### Backend changes

1. **90-day share key.** `rolling_90d` in `rollingDays`
   (`internal/stats/scope.go`), in the allowed keys
   (`internal/httpapi/routes_share.go`) and in the labels
   (`routes_share_page.go`). Stage 1.
2. **Moving shares in whole days.** `MovingRangeStart` in `scope.go` returns
   the start of the day N−1 days before today in the owner's timezone for the
   rolling keys, so a share shows the same range as its owner sees. Stage 1.
3. **Covers for top tracks.** `/top-tracks` returns `image_url`, using the
   same rule as the track detail endpoint. The field is already declared in
   `TrackCount` in `client.ts` and never filled. Stage 2.

Each change updates the OpenAPI description and the tests that check route
parity.

### Kept functions

Nothing in this list may disappear:

- Ranges: last 24 hours, 7, 30 and 365 days, all time, the six calendar
  ranges, custom dates. New: 90 days. Changed: "Last N days" counts whole
  days.
- Share links with fixed and moving ranges, and the narrowed range inside a
  shared view.
- Stat card dialog, album collage, artist race, sorting by listens or time.
- Search with the `/` shortcut.
- Account: rename, timezone, export (CSV, JSON, merges), weekly report on
  Discord, log out, delete account.
- Now playing, the Tidal connect banner, the import note, platform links,
  genre tags, the Admin link for admins.

Removed on purpose: the day/week/month switch on the trend charts of Overview,
detail and list pages.

## Stages

Each stage is one pull request and leaves every page usable on desktop and
phone, in both themes, signed in and shared.

1. **Frame.** Tokens, rail, time strip, phone bar and sheet, the range store
   changes with rolling ranges in whole days, backend changes 1 and 2, the
   shared layout, shared pages that follow the narrowed range, the guard
   against stale responses, the clock in mauve, removal of `TrendWave`. Old
   page bodies stay.
2. **Overview.** The page head component, hero, album wall, lists, Rhythm,
   Recent, backend change 3.
3. **Insights.** Head, three chapters, the sub-links in the rail, the heatmap
   highlight.
4. **Detail and list pages.** Heads for artist, album, track, genre and the
   three lists; title heads for the remaining pages; removal of components
   that are no longer used.

## Testing

- Pure functions get unit tests: the view rules of the strip, the mapping
  between strip selection and range store (including the snap to rolling
  ranges and a history shorter than the preset), rolling ranges in whole days
  across a timezone and a day boundary, the bucket tiers with the one- and
  two-day case, the ridge path builder, the Overview sentence, and the
  previous-period bounds.
- Backend: Go tests for the three changes.
- Component tests: time strip (keyboard, presets, readout), rail (current
  section, admin link, shared variant), page head.
- End to end: `header.spec.ts` is replaced by a shell spec. It checks the rail
  from 900 px up and the bar with its sheet below, no sideways scrolling at
  320, 390, 768, 1024, 1280 and 1440 px in both themes, and that moving the
  strip window changes the range parameters of the next requests. The checks
  in `narrow.spec.ts` stay.
- Each pull request shows screenshots at 1440×900 and 390×844 in both themes,
  taken against the fixtures.
- Each stage is checked on the deployed instance with real data before the
  next one starts.

## Decisions from the review and from planning

The look was agreed on mockups over four rounds. These points were settled
afterwards and are not visible in the mockups:

- Rolling ranges count whole days. The owner approved this change of what
  "Last 30 days" means.
- Three directions were shown first: a tide line as hero, a wall of covers,
  and a time window as the main control. All three were liked, so the design
  combines them and none was dropped.
- "Mauve only" does not extend to charts with several series. "Taste over
  time" has seven series, which shades of one colour cannot tell apart.
- Track covers on Overview need a backend change. The alternative, track rows
  without covers, was dropped because the mockup that was approved shows
  them.
- A preset that is longer than the user's history is still stored as a
  rolling range, so it keeps following the present as the history grows.
- Shared views draw no previous periods behind the Overview ridge, because a
  share's scope may not contain them. They also show no change against the
  previous period, as today.
- For "all time" the bucket follows the length of the history, so a new
  account with two months of listens gets a ridge of days and not of two
  months. The pages do not wait for the history: if it changes the bucket,
  they ask for the ridge again and keep the other answers.
- List pages use a head of 350 px, like Insights.
- The strip's date labels: the 1st and 15th read "Nov 1" and "Nov 15", months
  read "Nov", and January 1 reads as the year in every tier. Where that year
  would stand under the same year in the history row, it reads as its month
  instead ("Jan", or "Jan 1" in views of up to 120 days), except in views over
  1200 days, which label years only.

## Left to the builder

- Component boundaries and file names. The plans propose them; a better cut
  found while building is fine as long as the interfaces between stages hold.
- Layout between 900 and 1280 px, as long as nothing scrolls sideways and the
  hero stays readable.
- Timings and easing of transitions, within the existing duration tokens.
- Positioning of the search results and the popovers.
- Whether the rail sub-links for Insights highlight the chapter in view.
- When to reload the strip's history besides mount and import.
