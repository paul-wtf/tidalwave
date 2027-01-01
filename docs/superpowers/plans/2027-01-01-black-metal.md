# Black Metal colors for tidalwave: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** tidalwave is black and grey with one orange moon, and its two color-coded charts can be read without many hues.

**Architecture:** The palette lives in `tokens.css`. A new token `--glow` marks the one lit thing on a page. The taste chart gets names on its areas and one selected series, with the placement in a small pure function. The comparison clock draws two half-hour bars side by side.

**Tech Stack:** SvelteKit 3, Svelte 5, CSS custom properties, vitest with Testing Library, Playwright

**Spec:** `docs/superpowers/specs/2027-01-01-black-metal-design.md`

## Global Constraints

- All paths are relative to `frontend/`. All commands run there.
- Branch `feat/black-metal`. No change to layout, routes, the API or the backend, and no new dependency.
- The stored theme values stay `mocha` and `latte` under `tw-theme`.
- Text has at least 4.5:1, parts of a graphic at least 3:1, in both themes. Areas that step back behind a selected one are the only exception.
- On light ground `--glow` is for areas, never for text.
- Platform brand colors stay.
- No comments that retell the code. New comments are English.
- Conventional Commits, signed. No tool or AI attribution anywhere.

## Local setup

`pnpm install --frozen-lockfile` once. The e2e specs mock the API and build and serve the app themselves. Before Task 1, run `pnpm test` and `pnpm check` and write down the result. After Step 1 of Task 1, do the same with the e2e specs:

```bash
E2E_CHROMIUM="$CHROME_PATH" pnpm test:e2e
```

## Review Focus

1. A detail page with a cover: moon, line and links share the cover color, and no orange appears. (Task 2)
2. Two series of the same height at the same period, or one that is zero throughout: no name is drawn over another, and nothing divides by zero. (Task 3)
3. Selecting a series, then switching to decades: no stale name below the chart. (Task 3)
4. An hour in which only one of the two listened: one half bar, in its own half. (Task 4)
5. Hovering a bar on light ground: it changes visibly. (Task 6)

---

### Task 1: Palette and cover color

**Files:**
- Modify: `playwright.config.ts`, `src/lib/theme/tokens.css:1-200`, `src/lib/coverColor.ts:91-101`, `src/lib/stores/theme.ts`, `src/app.html`, `static/manifest.webmanifest`
- Create: `src/lib/theme/tokens.test.ts`, `src/lib/test/contrast.ts`
- Test: `src/lib/coverColor.test.ts:54-95`, `src/lib/components/PageHead.test.ts:412-430`

**Interfaces:**
- Produces: `contrast(a: string, b: string): number` for two `#rrggbb` values in `src/lib/test/contrast.ts`. It replaces the private copies in `coverColor.test.ts` and `PageHead.test.ts`.
- Produces: the tokens `--glow`, `--area`, `--area-text` and `--hover-filter` in both themes, next to the existing names. The old aliases and `--accent-cyan` still exist until Task 4. They point at new tokens: `--mauve: var(--accent)`, `--peach: var(--glow)`, `--accent-cyan: var(--glow)`.

- [ ] **Step 1: Let Playwright use an installed browser**

In `playwright.config.ts`, as linkhop does it:

```ts
  use: {
    baseURL: 'http://localhost:4173',
    // For machines on which Playwright's own Chromium cannot start.
    launchOptions: { executablePath: process.env.E2E_CHROMIUM || undefined }
  },
```

Run the e2e specs and write down the result.

- [ ] **Step 2: Write the failing tests**

`src/lib/theme/tokens.test.ts` reads `tokens.css`, splits it at `:root[data-theme='latte'] {` as `PageHead.test.ts` does, resolves `var()` and checks these pairs in both themes:

```ts
const TEXT: Array<[text: string, surfaces: string[]]> = [
  ['--text', ['--crust', '--mantle', '--base', '--surface0', '--ground', '--hero-top', '--hero-bottom']],
  ['--text-muted', ['--crust', '--mantle', '--base', '--surface0', '--ground', '--hero-top', '--hero-bottom']],
  ['--accent-text', ['--crust', '--mantle', '--base', '--surface0', '--ground', '--hero-top', '--hero-bottom']],
  ['--overlay2', ['--mantle', '--base', '--ground']],
  ['--success-text', ['--hero-top', '--hero-bottom']],
  ['--error-text', ['--base', '--surface0', '--ground', '--hero-top', '--hero-bottom']],
  ['--accent-contrast', ['--accent', '--accent-text', '--error', '--glow']],
  ['--area-text', ['--area']]
]; // at least 4.5

const SHAPES: Array<[shape: string, grounds: string[]]> = [
  ['--accent', ['--base', '--ground', '--surface0', '--hero-top', '--hero-bottom']],
  ['--glow', ['--base', '--ground', '--surface0', '--hero-top', '--hero-bottom']],
  ['--area', ['--ground']]
]; // at least 3
```

In `coverColor.test.ts`, `SURFACES` becomes `mocha: ['#000000', '#0a0a0a', '#121212']` and `latte: ['#d6d6d6', '#e6e6e6', '#ececec']`. The lightness test expects 0.55 for `latte`.

- [ ] **Step 3: Run them and see them fail**

Run: `pnpm vitest run src/lib/theme src/lib/coverColor.test.ts`
Expected: FAIL. The cover cases report about 4.21 for text and 2.98 for charts in `latte`.

- [ ] **Step 4: Change the values**

- `tokens.css`: both blocks as in the spec, the colors of `--wallpaper` included. The paths stay character for character. The moon in it is `#e78a53` in dark and `#a8501c` in light, at the opacities of today. Rewrite the comments that name Catppuccin, mauve or Latte measurements.
- `coverColor.ts`: `latte` lightness 0.55, `LATTE_TEXT_LIGHTNESS` 0.46, and the comment above `TONES` without "stock mauve".
- `theme.ts`: one comment on the type: the stored names are older than the palette and stay so that saved choices keep working.
- `app.html` and manifest: `#000000`.

- [ ] **Step 5: Run everything**

Run: `pnpm test && pnpm check`, then the e2e command
Expected: PASS. If a test pins an old hex value, update the value, never the threshold.

- [ ] **Step 6: Commit**

```bash
git add playwright.config.ts src static
git commit -m "feat(theme): switch to the Black Metal palette"
```

### Task 2: The moon is the light

**Files:**
- Modify: `src/lib/components/PageHead.svelte:256-257,500-540,605-611,644`
- Test: `src/lib/components/PageHead.test.ts:305-316,431-444`

**Interfaces:**
- Consumes: `--glow` from Task 1.
- Produces: `PageHead` sets `--glow` inline to its `accent` when it gets one.

- [ ] **Step 1: Write the failing tests**

- `` it('lights the moon in the cover color when there is one') ``: with `accent: '#f38ba8'` the head has `style.getPropertyValue('--glow')` equal to `#f38ba8`. Without `accent` it is empty.
- `` it('does not paint a falling number as an error') ``: the source of `PageHead.svelte` has `.page-head .down` with `var(--accent-text)`. The existing contrast test reads the token from there and keeps working.

- [ ] **Step 2: Run them and see them fail**

Run: `pnpm vitest run src/lib/components/PageHead.test.ts`
Expected: FAIL in both.

- [ ] **Step 3: Implement**

- `style:--glow={accent}` beside `style:--accent`.
- `.halo, .disc { fill: var(--glow) }`. The opacity of `.halo` stays.
- `.sentence` color `--text-muted`, `.down` color `--accent-text`.
- The shadow of `.tip` becomes `var(--glass-shadow)`.

- [ ] **Step 4: Run and commit**

Run: `pnpm test && pnpm check`
Expected: PASS.

```bash
git add src/lib/components/PageHead.svelte src/lib/components/PageHead.test.ts
git commit -m "feat(head): make the moon the one orange thing on the page"
```

### Task 3: Taste over time without seven hues

**Files:**
- Create: `src/lib/areaName.ts`, `src/lib/areaName.test.ts`
- Modify: `src/lib/components/TasteEvolution.svelte`
- Test: `src/lib/components/TasteEvolution.test.ts`, `tests/e2e/narrow.spec.ts:118-165`

**Interfaces:**
- Consumes: `--area`, `--area-text`, `--glow`, `--accent-contrast`, `--ground`.
- Produces:

```ts
/** Where a name of `textWidth` fits into an area, or null. Everything in pixels, y down. */
export function areaName(
  tops: number[], bottoms: number[], width: number, textWidth: number
): { x: number; y: number } | null;
```

Rule: take the period with the greatest height. Center the text there and push it inside `[0, width]`. Over the span of the text, the lowest top edge and the highest bottom edge (at both ends, interpolated, and at every period between) must be at least 16 px apart. `y` is the middle between them.

- [ ] **Step 1: Write the failing tests for `areaName`**

```ts
it('puts the name at the tallest period', () => {
  expect(areaName([80, 40, 80], [100, 100, 100], 200, 20)).toEqual({ x: 100, y: 72 });
});
it('keeps the name inside the chart at the first and last period', () => {
  expect(areaName([0, 0], [60, 60], 200, 50)).toEqual({ x: 25, y: 30 });
});
it('leaves the name out of a thin area', () => {
  expect(areaName([85, 85], [100, 100], 200, 20)).toBeNull();
});
it('leaves the name out where a slope would cut it', () => {
  expect(areaName([100, 60, 100], [100, 100, 100], 200, 180)).toBeNull();
});
it('leaves a name that is wider than the chart out', () => {
  expect(areaName([0, 0], [60, 60], 40, 50)).toBeNull();
});
```

- [ ] **Step 2: Run, implement, run**

Run: `pnpm vitest run src/lib/areaName.test.ts`
Expected: FAIL (module missing), then PASS.

- [ ] **Step 3: Write the failing component tests**

With three genres (`rock` `[40, 60]`, `jazz` `[30, 20]`, `folk` `[1, 1]`) and one decade (`2010s`):

- `names every series as a button`: a group "Series" holds three buttons, none pressed.
- `selects a series by button and clears it again`: after a click on `rock` it is pressed and the text `rock: 100 listens` is there. After a second click neither is true.
- `selects a series by its area`: a click on the second polygon presses `jazz`.
- `has one selected series at a time`: clicking `rock`, then `jazz`, leaves only `jazz` pressed.
- `forgets the selection when the dimension changes`: select `rock`, click "Decades", then no series button is pressed and no text with `rock` is left.
- `keeps the selection across months and years`: select `rock`, `rerender` with `bucket: 'year'` and new values, `rock` is still pressed. With data that has no `rock`, nothing is pressed.
- `draws a series without listens`: with values `[0, 0]` its button exists and no coordinate contains `NaN`.

The existing test that counts unpressed buttons looks only inside the groups "Dimension" and "Granularity".

- [ ] **Step 4: Run them and see them fail**

Run: `pnpm vitest run src/lib/components/TasteEvolution.test.ts`
Expected: FAIL, there is no group "Series".

- [ ] **Step 5: Implement**

- State: `selected: string | null`, `hovered: string | null`. What is shown is `hovered ?? selected`, and only if the series exists. Store the name, not the index. Changing the dimension sets both to `null`.
- Remove `COLORS`, the swatches and the legend.
- All polygons are `--area` at full opacity. With something shown, that one is `--glow` and the others `--surface0`.
- Draw the 2 px lines between areas as own `<polyline>` elements in `--ground` with `vector-effect: non-scaling-stroke`, one along the top of every area but the last. A stroke on the polygons would change their bounding box, which `narrow.spec.ts` measures.
- Names are `aria-hidden` spans in a layer before the SVG, inside a wrapper with `position: relative`, above the SVG by `z-index`, with `pointer-events: none`. `.axis` has to stay the direct sibling after the SVG. Font 11 px, width `name.length * 6.6` px. The width of the chart comes from `bind:clientWidth`. Heights are pixels already, because the SVG is 200 px high and its `viewBox` too.
- Name color: `--area-text`, `--accent-contrast` on the shown area, `--text` on the others while something is shown.
- Below the axis a line with `aria-live="polite"` and `min-height: 1lh`, so that nothing jumps: `{name}: {formatCount(total)} listens`. Below it the button group, styled like `.switch button`, with `flex-wrap`.
- Polygons take `onclick`, `onpointerenter` and `onpointerleave`, the last two only for `pointerType === 'mouse'`. Svelte warns about clicks without keys. Ignore that with the reason that the buttons do the same.

- [ ] **Step 6: Extend the e2e spec**

In `narrow.spec.ts`, at 320 and 1440 px with three series of which one is thin: every visible name lies inside the chart, no two names overlap, the thin series has a button and no name, and the page does not scroll sideways.

- [ ] **Step 7: Run and commit**

Run: `pnpm test && pnpm check`, then `E2E_CHROMIUM="$CHROME_PATH" pnpm test:e2e narrow`
Expected: PASS.

```bash
git add src tests
git commit -m "feat(insights): name the areas of the taste chart and light one"
```

### Task 4: Two people side by side

**Files:**
- Modify: `src/lib/dial.ts:11`, `src/lib/components/CompareView.svelte:67-83,240-256,345-352,481-498`, `src/lib/theme/tokens.css` (aliases)
- Test: `src/lib/dial.test.ts`, `src/lib/components/CompareView.test.ts`

**Interfaces:**
- Produces: `dialSector(hour, inner, outer, gap = 0.12, part: [from: number, to: number] = [0, 1])`, where `part` is a share of the hour. Existing calls draw the same path as before.

- [ ] **Step 1: Write the failing tests**

```ts
it('splits an hour into two halves that meet in the middle', () => {
  expect(dialSector(0, 40, 80, 0.12, [0, 0.5])).toContain('L1.26,-79.99 A80,80 0 0 1 10.44,-79.32');
  expect(dialSector(0, 40, 80, 0.12, [0.5, 1])).toContain('L10.44,-79.32 A80,80 0 0 1 19.49,-77.59');
});
it('draws a whole hour when no part is given', () => {
  expect(dialSector(3, 40, 80)).toBe(
    'M28.73,-27.84 L57.45,-55.67 A80,80 0 0 1 68.65,-41.08 L34.32,-20.54 A40,40 0 0 0 28.73,-27.84 Z'
  );
});
```

The gap stays at both ends of the hour. `part` divides what lies between: from `hour + gap / 2 + part[0] * (1 - gap)`.

In `CompareView.test.ts`: with one hour in which only the partner listened, that hour has a `.clk-partner` and no `.clk-you`. The image is labeled "Side-by-side 24-hour listening clock".

- [ ] **Step 2: Run them and see them fail**

Run: `pnpm vitest run src/lib/dial.test.ts src/lib/components/CompareView.test.ts`
Expected: FAIL in the halves and in both new `CompareView` cases. "draws a whole hour" passes, because it pins the path of today.

- [ ] **Step 3: Implement**

- You take `[0, 0.5]`, the partner `[0.5, 1]`. Both at full opacity.
- `.them` and `.clk-partner` use `--glow`. `.clk-mark` keeps `--overlay2`.
- Remove `--accent-cyan`, `--mauve`, `--blue`, `--peach`, `--subtext`, `--surface` and `--base-legacy` from `tokens.css`.

- [ ] **Step 4: Check that no alias is used anymore**

Run: `git grep -nE 'var\(--(accent-cyan|mauve|blue|peach|teal|pink|yellow|overlay1|subtext|surface|base-legacy)[,)]' -- src`
Expected: no output.

- [ ] **Step 5: Run and commit**

Run: `pnpm test && pnpm check`
Expected: PASS.

```bash
git add src
git commit -m "feat(compare): put both clocks side by side"
```

### Task 5: Stat card, covers and small parts

**Files:**
- Modify: `src/lib/statCard.ts:19-40`, `src/lib/components/StatCardDialog.svelte:58-66`, `AlbumTile.svelte:36-40,67,77`, `TimeStrip.svelte:425-432`, `Search.svelte:227` (all in `src/lib/components/`), `src/lib/platforms.ts:49-50`, `src/lib/theme/tokens.css:302`, `static/favicon.svg`
- Test: `src/lib/statCard.test.ts`, `src/lib/components/StatCardDialog.test.ts`, `tests/e2e/narrow.spec.ts` or `shell.spec.ts` for the time strip

- [ ] **Step 1: Write the failing tests**

- `statCard.test.ts`, for both palettes: `text`, `muted`, `dim` on `bg` and `panel`, and `text`, `muted`, `accent` on `surface` reach 4.5:1. `accent` and `secondary` on `surface` reach 3:1. Read them from `CARD_PALETTES` and use `contrast` from `src/lib/test/contrast.ts`. `dim` is not checked on `surface`, where the card never draws it.
- `StatCardDialog.test.ts`: the radios are labeled "Dark" and "Light".
- e2e, in both themes: a month name in the time strip has at least 4.5:1. Use the `contrast` helper from `narrow.spec.ts`.

- [ ] **Step 2: Run them and see them fail**

Run: `pnpm vitest run src/lib/statCard.test.ts src/lib/components/StatCardDialog.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

- Stat card palettes from the table in the spec.
- `AlbumTile`: `--on-scrim: #c1c1c1`, `--on-scrim-muted: #999999`, badge `#000000e6`, gradient `transparent, #000000e6 55%, #000000f5`.
- `TimeStrip`: `.labels` uses `--overlay2`. Remove the rule for `latte`.
- `LINKHOP_BRAND = 'var(--text)'`, with a comment that a fixed grey would vanish in one of the themes.
- `.side-panel` and the panel in `Search.svelte`: `var(--glass-shadow)`.
- Favicon: tile `#c1c1c1`, letters `#000000`.

- [ ] **Step 4: Run and commit**

Run: `pnpm test && pnpm check`, then the e2e command
Expected: PASS.

```bash
git add src static tests
git commit -m "feat(theme): match stat card, covers and time strip"
```

### Task 6: Hover that can be seen

**Files:**
- Modify in `src/lib/components/`: `AlbumRuns`, `ArtistRace`, `ComparePage`, `CompareView`, `DetailHead`, `Discoveries`, `Genres`, `HistoryPage`, `Milestones`, `NowPlaying`, `OnThisDay`, `RankList`, `RecentStrip`, `SectionHead`, `Sessions`, `ShowAll`, `TrackPage`, `YearReview`, `ConnectTidalBanner`, `InviteAccept`, `ConnectButton`, `ChooseName`, `ListeningClock`; and `src/lib/theme/tokens.css:468-470`
- Create: `src/lib/theme/hover.test.ts`
- Test: `tests/e2e/controls.spec.ts`

- [ ] **Step 1: Write the failing tests**

`hover.test.ts` reads the styles, so that no component is missed:

```ts
const DIR = 'src/lib/components';
it.each(readdirSync(DIR).filter((file) => file.endsWith('.svelte')))(
  '%s underlines text that takes the accent color on hover',
  (file) => {
    const css = readFileSync(`${DIR}/${file}`, 'utf8').split('<style>')[1] ?? '';
    for (const [, selector, body] of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      if (!selector.includes(':hover') || !/(^|[\s;])color: var\(--accent-text\)/.test(body)) continue;
      expect(body, selector.trim()).toContain('text-decoration: underline');
    }
  }
);
```

`controls.spec.ts`, for `mocha` and `latte`:

- `` `links show hover without relying on color in ${theme}` ``: a ranked name on the overview (`RankList .name`), an artist in `/history` and a link in `.facts` on an album page have `text-decoration-line: none` at rest and `underline` during hover.
- `` `a segment of the clock changes on hover in ${theme}` ``: on `/insights`, `filter` of a hovered `.seg` in the listening clock is `brightness(1.18)` in `mocha` and `brightness(0.6)` in `latte`.

- [ ] **Step 2: Run them and see them fail**

Run: `pnpm vitest run src/lib/theme/hover.test.ts`, then `E2E_CHROMIUM="$CHROME_PATH" pnpm test:e2e controls`
Expected: FAIL. The unit test names 18 components. The clock fails only in `latte`, since 1.18 is the value of today.

- [ ] **Step 3: Implement**

- Each hover rule that sets `color: var(--accent-text)` on text also gets `text-decoration: underline; text-underline-offset: 3px;`. The unit test lists them. In `RecentStrip` and `YearReview` the underline goes on the name, not on the whole card.
- `ConnectTidalBanner a`, `CompareView .msg a`, `InviteAccept a`: underlined at rest.
- `ConnectButton` and `ChooseName`: `background: var(--accent)` on hover instead of the filter.
- `ListeningClock .seg:hover` and `.barchart .col:hover .bar`: `filter: var(--hover-filter)`.

- [ ] **Step 4: Check that nothing of the old palette is left**

Run:

```bash
git grep -niE 'catppuccin|mauve|#(11111b|181825|1e1e2e|cba6f7|8839ef|89b4fa|89dceb|cdd6f4|a6adc8|dce0e8|eff1f5|e6e9ef)' -- src static
```

Expected: no output, apart from test data that names a cover color on purpose.

- [ ] **Step 5: Run and commit**

Run: `pnpm test && pnpm check`, then the e2e command
Expected: PASS.

```bash
git add src tests
git commit -m "feat(theme): underline links on hover"
```

### Task 7: Look at the result

- [ ] **Step 1: Take screenshots with the e2e fixtures**

Overview, insights with a selected and an unselected taste chart, compare, an album with a colorful cover, one with a grey cover, one without, and both stat cards. Each dark and light, at 390 and 1280 px. The script is throwaway and stays out of the repo.

- [ ] **Step 2: Check each picture**

On the overview only moon and covers have a color, apart from the teal of a rising number. Names in the taste chart can be read and do not touch an edge. In the clock the two people can be told apart. Fix what does not hold and run the tests of the task it belongs to again.

- [ ] **Step 3: Run everything once more**

Run: `pnpm test && pnpm check && pnpm build`, then the e2e command
Expected: PASS.
