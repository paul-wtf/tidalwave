# Black Metal colors for tidalwave

Date: 2027-01-01
Status: waiting for approval

## Why

linkhop, tidalwave and paul.wtf share one look: ridgelines, a moon, JetBrains
Mono, a frame with concave corners. Until now they also shared Catppuccin.
Paul's desktop has moved to Black Metal (Bathory), and the three sites follow.

All three get the same rule: **only what gives light has a color.** In
tidalwave that is the moon over the busiest day. It becomes the one orange
element on the overview, and the covers bring the rest of the color. Artist,
album and track pages keep taking their color from the cover.

Two charts need more than new colors. "Taste over time" tells up to seven
series apart by hue, and nobody can tell seven greys apart. The comparison of
two people draws two translucent bars on top of each other, and grey over
orange turns to mud.

## Goals

- The dark theme uses Black Metal, the light theme a neutral grey counterpart.
- Both charts can be read without telling many hues apart.
- Text has a contrast of at least 4.5:1, parts of a graphic at least 3:1, in
  both themes.
- Every hover, selected and pressed state can still be seen.

## Non-goals

- No change to layout, type, spacing, routes, the API or the backend.
- No new chart library.
- The stored theme values stay `mocha` and `latte` (`tw-theme`). Visitors never
  see them, and a rename would touch about ten test files and need a migration.
  The code then uses names that no longer fit the colors. One comment in
  `theme.ts` says so.
- Platform brand colors stay.

It would be a failure if the charts got prettier and harder to read.

## Approaches

| | What | Cost |
|---|---|---|
| **A (chosen by Paul)** | All three sites change, dark and light | tidalwave loses its mauve as a mark of its own |
| B | Only the homepage changes | The family falls apart, and the homepage shows blue and mauve previews in black windows |
| C | Black Metal as an extra theme everywhere | Three palettes to maintain, and few visitors would see it |

For the taste chart, a ramp of seven greys with a legend was ruled out because
the legend could not be matched to the areas. Small separate charts per genre
were ruled out because they no longer show shares of a whole.

## Colors

All in `frontend/src/lib/theme/tokens.css`. Existing names stay. `--glow`,
`--area`, `--area-text` and `--hover-filter` are new.

| Token | Dark (`mocha`) | Light (`latte`) |
|---|---|---|
| `--crust`, `--mantle` | `#000000` | `#d6d6d6` |
| `--base` | `#121212` | `#ececec` |
| `--surface0` | `#222222` | `#c4c4c4` |
| `--surface1` | `#333333` | `#b0b0b0` |
| `--overlay0` (decoration only) | `#444444` | `#8c8c8c` |
| `--overlay2` | `#999999` | `#5a5a5a` |
| `--subtext0` | `#999999` | `#4a4a4a` |
| `--subtext1` | `#aaaaaa` | `#3c3c3c` |
| `--text` | `#c1c1c1` | `#121212` |
| `--text-muted`, `--text-dim` | `#999999` | `#3c3c3c` |
| `--accent` | `#c1c1c1` | `#3c3c3c` |
| `--accent-text` | `#e6e6e6` | `#121212` |
| `--accent-contrast` | `var(--crust)` | `var(--base)` |
| `--accent-soft` | `rgba(193, 193, 193, 0.16)` | `rgba(18, 18, 18, 0.12)` |
| `--glow` | `#e78a53` | `#a8501c` |
| `--success`, `--success-text` | `#5f8787` | `#2a5555` |
| `--warning` | `#fbcb97` | `#5e4300` |
| `--error`, `--error-text` | `#e78a53` | `#7a340a` |
| `--error-soft` | `rgba(231, 138, 83, 0.16)` | `rgba(122, 52, 10, 0.1)` |
| `--area` | `#5f5f5f` | `#6a6a6a` |
| `--area-text` | `#e6e6e6` | `#ececec` |
| `--ground` | `#000000` | `#e6e6e6` |
| `--hero-top`, `--hero-bottom` | `#000000`, `#0a0a0a` | `#d6d6d6`, `#e0e0e0` |
| `--ridge-1`, `--ridge-2` | `#1c1c1c`, `#262626` | `#c9c9c9`, `#bdbdbd` |
| `--glass-shadow` | `0 0 0 1px var(--surface1)` | `0 0 0 1px var(--surface1)` |
| `--hover-filter` | `brightness(1.18)` | `brightness(0.6)` |

The ridgelines in `--wallpaper` become `#1c1c1c #141414 #0b0b0b #000000` in
dark and `#c9c9c9 #bdbdbd #b4b4b4 #a8a8a8` in light. Its moon takes the value of
`--glow` at the same low opacity.

`--accent-cyan` and the old aliases `--mauve`, `--blue`, `--peach`, `--subtext`
and `--surface` go once nothing uses them anymore.

On light ground `--glow` is for areas only. It reaches 3.8:1 on `#d6d6d6`,
which is enough for a shape and too little for text.

## Page head

- `.halo` and `.disc` take `--glow` on pages without a cover color. On a detail
  page the moon keeps the cover color, so the color there has one source.
- The sentence under the number becomes `--text-muted`. Its `strong` parts stay
  `--accent-text` and stand out because they are brighter.
- Line and bars follow `--accent`.
- A rising number keeps `--success-text`. A falling one (`.down`) becomes
  `--accent-text` instead of `--error-text`. Listening less is not an error, and
  in orange it would compete with the moon. The minus sign already says it.

## Taste over time

`TasteEvolution.svelte` keeps the stacked areas and both switches.

- All areas are `--area`, with a 2 px line in `--ground` between them. The line
  has at least 3:1 against the areas. No area has a color of its own.
- Each area carries its name in `--area-text` at the period where it is tallest,
  as HTML above the SVG, which is stretched and would distort text. The name is
  left out where the area is lower than 16 px or the name does not fit the width.
- The legend becomes a row of buttons, one per series, without swatches. All
  series are listed, including those too thin for a name.
- Pressing a button or an area selects that series. Its area turns `--glow` and
  its name `--accent-contrast`. All other areas step back to `--surface0` with
  names in `--text`, so the selected one also stands out by brightness. A line
  below the chart gives the name and the listens. Pressing again clears it.
  Hovering with a mouse shows the same without selecting.
- Nothing is selected at first. Switching between genres and decades clears the
  selection. Switching between months and years keeps it if the series still
  exists.
- The buttons carry `aria-pressed` and work with the keyboard. The areas are a
  shortcut for the pointer and stay out of the tab order.

## Comparison

`CompareView.svelte`: you are `--accent`, the other person is `--glow`, in the
bars, the keys and the clock.

In the clock both bars start at the same radius and lie on top of each other.
They now stand side by side, each in its half of the hour, at full opacity.
`dialSector` in `lib/dial.ts` gets a way to draw half an hour. The listening
clock, which draws a single person, looks as before. The label of the clock says
"Side-by-side" instead of "Overlaid".

## Cover color

`coverColor.ts` gives every cover the same lightness per theme. On the new light
ground the worst hue reaches 2.98:1 in charts and 4.21:1 as text, both just
short. Light changes from 0.56 to 0.55, and `LATTE_TEXT_LIGHTNESS` from 0.48 to
0.46. That gives 3.1:1 and 4.6:1. Dark keeps 0.8 and reaches at least 8:1.

## States that today differ only by color

About 15 components turn text into the accent on hover. In dark, `#c1c1c1` to
`#e6e6e6` is a small step, and in light the two are the same color. Text links
therefore also underline on hover (`text-underline-offset: 3px`). These are
`AlbumRuns`, `ArtistRace`, `ComparePage`, `CompareView`, `DetailHead`,
`Discoveries`, `Genres`, `HistoryPage`, `Milestones`, `NowPlaying`, `OnThisDay`,
`RankList`, `RecentStrip`, `SectionHead`, `Sessions`, `ShowAll`, `TrackPage` and
`YearReview`.

Links that are always in the accent color get a permanent underline where they
have none: `ConnectTidalBanner`, `CompareView` `.msg a` and `InviteAccept`.

`--hover-filter` replaces the fixed `brightness()` on chart parts, in
`ListeningClock` and on the bars in `tokens.css`. The buttons in `ConnectButton`
and `ChooseName` turn `--accent` on hover, like every `.primary` button.

## Other places

- `TimeStrip.svelte`: month names go from `--overlay0` to `--overlay2`, and the
  exception for light goes. They would otherwise have 2.2:1.
- `AlbumTile.svelte`: text on covers becomes `#c1c1c1` and `#999999`, the rank
  badge `#000000e6`, the gradient black. Both themes share it, as before.
- `statCard.ts`: see the table below. The buttons in `StatCardDialog` say "Dark"
  and "Light" instead of "Mocha" and "Latte".
- `platforms.ts`: linkhop's hover tint becomes `var(--text)`. A fixed `#c1c1c1`
  would vanish on light ground.
- The fixed shadows in `tokens.css` (`.side-panel`), `PageHead.svelte` (`.tip`)
  and `Search.svelte` become `--glass-shadow`.
- `app.html` and `manifest.webmanifest`: `#000000`.
- `favicon.svg`: `#c1c1c1` tile with `#000000` letters.

| Stat card | Dark | Light |
|---|---|---|
| `bg` | `#000000` | `#d6d6d6` |
| `panel` | `#121212` | `#ececec` |
| `surface` | `#222222` | `#c4c4c4` |
| `text` | `#c1c1c1` | `#121212` |
| `muted` | `#999999` | `#3c3c3c` |
| `dim` | `#888888` | `#5a5a5a` |
| `accent` (also text) | `#e78a53` | `#7a340a` |
| `secondary` | `#888888` | `#6a6a6a` |

## Error cases

- Fewer than two periods: the existing empty text stays.
- One series only: one area, one name, one button.
- A cover that is grey or cannot be read: the detail page falls back to
  `--accent`, and the moon to `--glow`.
- `var(--teal)`, `var(--pink)`, `var(--yellow)` and `var(--overlay1)` in the
  taste chart were never defined and always used their fallback. They go.

## Tests

- `TasteEvolution.test.ts`: select by button and by area, clear, switch the
  dimension, keep the selection across months and years, a thin series has a
  button and no name. The existing check that counts unpressed buttons looks only
  at the two switches from now on.
- `narrow.spec.ts` expects the axis right after the SVG, so the names must not
  come between them.
- `dial.test.ts`: two halves fill the hour and do not overlap.
- `coverColor.test.ts`: the new surfaces. With the old lightness the light cases
  have to fail.
- `PageHead.test.ts`, `DetailHead.test.ts`: new values. The contrast checks stay.
- `statCard.test.ts`: a new contrast check for every text color of the card.
- A new unit test reads `tokens.css` and checks a list of text and surface pairs
  in both themes, as linkhop does in `tokens.test.ts`. The list holds the pairs
  that occur, among them `--overlay2` on `--mantle` and `--ground`.
- The existing e2e specs run in both themes and have to pass. A new one checks
  that a hovered link looks different.
- Looked at in a real browser with the demo data: overview, insights, compare,
  an album with a cover and one without, stat card, each dark and light, at 390
  and 1280 px.

## Order

Second, after linkhop. paul.wtf follows and shows a preview of this site. Each
repo gets one pull request.

## Left to the builder

How the widest point of a name is measured, the signature of the half hour in
`dialSector`, and how commits are split.
