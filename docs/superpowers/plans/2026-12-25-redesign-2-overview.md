# Redesign Stage 2 (Page Head and Overview) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the page head component and rebuild Overview around it: one large number, one sentence, the ridge of the selected range in front of the two previous periods, an album wall, and a body without cards.

**Architecture:** Geometry (`lib/ridge.ts`), period arithmetic (`lib/periods.ts`) and the texts of Overview (`lib/overview.ts`) are pure functions with unit tests. `PageHead.svelte` draws eyebrow, title or statement, sentence, meta line and ridge for every page; stages 3 and 4 reuse it unchanged. `Dashboard.svelte` keeps its name and its data loading and gets a new template made of `PageHead`, `AlbumWall`, `RankList`, `Rhythm` and `RecentStrip`.

**Tech Stack:** SvelteKit with Svelte 5 runes, TypeScript, hand-written SVG, vitest with Testing Library, Playwright; Go for one backend change.

**Spec:** `docs/superpowers/specs/2026-12-25-redesign-design.md` (sections "Buckets", "Page head", "Overview", "Backend changes" 3). Mockup: `docs/superpowers/specs/2026-12-25-redesign-mockups/pages.html`, view Overview, and `strip-and-phone.html#v=phone`.

**Branch:** `feat/redesign-overview`, created from `master` after stage 1 is merged.

**Before starting:** this plan names things stage 1 produced. Check them against `master`: `Span`, `addDays`, `diffDays`, `spanDays`, `localDate` in `lib/days.ts`; `smooth`, `spanText` in `lib/strip.ts`; `selectionSpan`, `rangeQuery`, `PageQuery` in `stores/range.ts`; `sharedQuery` in `stores/sharedRange.ts`; `history` in `stores/history.ts`; `Shell.svelte`; the tokens `--ground`, `--hero-top`, `--hero-bottom`, `--ridge-1`, `--ridge-2`. Where a name differs, the code wins and this plan is read accordingly.

## Global Constraints

- No new dependencies. JetBrains Mono everywhere. Radii only from the tokens (8, 10, 16 px). No pill shapes, no decorative borders, no second accent colour. Gradients only inside page heads and on the scrim of an album tile.
- Phone below 900 px, desktop from 900 px. Text in heads and bodies aligns to a centred column of at most 1240 px; ridges span the full content width.
- `prefers-reduced-motion` turns off every transition this stage adds.
- Phone, Latte and shared views work when the stage is done.
- Nothing from the spec's "Kept functions" list disappears. Removed on purpose in this stage: the day/week/month switch on Overview's trend charts.
- Fixtures and screenshots contain no real cover art.
- Everything committed is English. Conventional Commits. Code comments only where the code cannot say it.
- Commands use `pnpm`; where it is not on `PATH`, `corepack pnpm` or the binaries in `frontend/node_modules/.bin` do the same. Go tests need PostgreSQL, see `backend/README.md`.

## Review Focus

1. Fewer than ten albums, albums without a cover, and listens without an album name: the wall keeps its grid and shows no broken image. Tests in Task 6.
2. Very long album, artist and track names at 320 and 390 px: no sideways scrolling on Overview. Test in Task 7 (end to end).
3. Listens whose duration is unknown: with the metric "time" the number is zero, the note about unknown durations is visible, and there is no moon. Test in Task 7.
4. A previous period without listens (a new account): no flat ridge is drawn behind the front one. Test in Task 7.
5. The busiest bucket at the very start or end of the range: the moon's label stays inside the head. Test in Task 5.

---

## File Structure

| File | Responsibility |
| --- | --- |
| `frontend/src/lib/ridge.ts` | Ridge geometry: points, paths, peak, nearest bucket |
| `frontend/src/lib/periods.ts` | Bounds of the two previous periods; when a range is too short for buckets |
| `frontend/src/lib/overview.ts` | Sentence, busiest label, headline side, quiet stretch, eyebrow |
| `frontend/src/lib/components/PageHead.svelte` | The head of every page |
| `frontend/src/lib/components/AlbumWall.svelte` | Ten covers on the 6-column grid |
| `frontend/src/lib/components/RankList.svelte` | Rows with rank, cover, name, bar and count |
| `frontend/src/lib/components/Rhythm.svelte` | Clock, weekday bars, three facts |
| `frontend/src/lib/components/RecentStrip.svelte` | Recent listens as a row of covers |
| `frontend/src/lib/components/Dashboard.svelte` | Overview: loading and assembly (rewritten template) |

---

### Task 1: Backend: covers for top tracks

**Files:**
- Modify: `backend/internal/stats/queries.go` (`TopTracks`), `backend/openapi.json` (the item schema of `/top-tracks`, own and shared)
- Regenerate: `frontend/src/lib/api/schema.d.ts`
- Test: the test file that covers `TopTracks` in `backend/internal/stats/`, and the route test for `/stats/top-tracks`

**Interfaces:**
- Produces: every item of `/stats/top-tracks` and its shared counterpart carries `image_url` (string or null): the cover of the album the track was played on most within the scope, among albums that have art. This is the rule the track detail query in `details.go` uses.

- [ ] **Step 1: Write the failing test**

`TestTopTracksCarryTheCoverOfTheirMostPlayedAlbum`: track "Aerodynamic" by "Daft Punk" is played three times on album "Discovery" (art `https://img.test/discovery.jpg`) and once on "Alive 2007" (art `https://img.test/alive.jpg`); track "Storm" has no album art. `TopTracks` returns `image_url` `https://img.test/discovery.jpg` for the first and `nil` for the second. Counts and order are unchanged. Extend the route test so the response validates against the schema with the new field.

- [ ] **Step 2: Run it and see it fail**

Run: `cd backend && CGO_ENABLED=0 go test ./internal/stats/ ./internal/httpapi/ -run 'TopTracks' -count=1`
Expected: FAIL, `ImageURL` is nil for "Aerodynamic".

- [ ] **Step 3: Implement**

Select the cover per track row with a correlated subquery over `listens` joined to `album_art`, restricted by the same scope, ordered by play count. Scan it into `TrackCount.ImageURL`. Add `image_url` (nullable string) to the schema, then `cd frontend && pnpm gen:api`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd backend && CGO_ENABLED=0 go test ./... -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend frontend/src/lib/api/schema.d.ts
git commit -m "feat(backend): top tracks carry the cover of their most played album"
```

---

### Task 2: Ridge geometry

**Files:**
- Create: `frontend/src/lib/ridge.ts`, `frontend/src/lib/ridge.test.ts`

**Interfaces:**
- Produces:

```ts
export type RidgeBox = { width: number; floor: number; swing: number };  // floor: y of zero; swing: height of the maximum
export type Point = [number, number];
export function ridgePoints(values: number[], max: number, box: RidgeBox): Point[];
export function ridgeLine(points: Point[]): string;                     // 'M0,424L50,298…'
export function ridgeArea(points: Point[], bottom: number): string;     // the line, closed along y = bottom
export function peakIndex(values: number[]): number | null;             // first maximum; null when all are zero
export function nearestIndex(x: number, width: number, count: number): number;
export const HERO = { height: 452, front: { floor: 424, swing: 252 }, near: { floor: 398, swing: 190 }, far: { floor: 362, swing: 140 } };
export const HERO_PHONE = { height: 180, front: { floor: 168, swing: 110 }, near: { floor: 156, swing: 80 } };
export const SMALL = { swing: 84, lift: 16 };                           // floor = head height − lift
```

- [ ] **Step 1: Write the failing tests**

```ts
const box = { width: 100, floor: 424, swing: 252 };
it('spreads buckets over the width and scales them to the swing', () => {
  expect(ridgePoints([0, 5, 10], 10, box)).toEqual([[0, 424], [50, 298], [100, 172]]);
});
it('stays on the floor without listens', () => {
  expect(ridgePoints([0, 0, 0], 0, box)).toEqual([[0, 424], [50, 424], [100, 424]]);
});
it('builds the line and the closed area', () => {
  const p = ridgePoints([0, 5, 10], 10, box);
  expect(ridgeLine(p)).toBe('M0,424L50,298L100,172');
  expect(ridgeArea(p, 452)).toBe('M0,424L50,298L100,172L100,452L0,452Z');
});
it('finds the first peak, or none', () => {
  expect(peakIndex([1, 9, 9, 2])).toBe(1);
  expect(peakIndex([0, 0])).toBeNull();
});
it('maps a pointer position to the nearest bucket', () => {
  expect(nearestIndex(0, 100, 3)).toBe(0);
  expect(nearestIndex(74, 100, 3)).toBe(1);
  expect(nearestIndex(76, 100, 3)).toBe(2);
  expect(nearestIndex(500, 100, 3)).toBe(2);
});
```

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/ridge.test.ts`
Expected: FAIL, module not found.

- [ ] **Step 3: Implement `ridge.ts`**

Coordinates are rounded to one decimal. The front ridge is a polyline; smoothing of the ridges behind happens on the values (`smooth` from `strip.ts`), not on the path.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/ridge.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/ridge.ts frontend/src/lib/ridge.test.ts
git commit -m "feat(frontend): ridge geometry"
```

---

### Task 3: Previous periods

**Files:**
- Create: `frontend/src/lib/periods.ts`, `frontend/src/lib/periods.test.ts`

**Interfaces:**
- Consumes: `RangeSel`, `selectionSpan` from `stores/range.ts`; day helpers from `lib/days.ts`.
- Produces:

```ts
export function previousBounds(sel: RangeSel, tz: string, now: Date): [StatsParams, StatsParams] | null;
// the nearer period first, each as { start, end } with an exclusive end; null for all time and for 24 hours
export function ridgeSource(sel: RangeSel, tz: string, now: Date): 'buckets' | 'clock';
// 'clock' when the selection covers one or two days
```

Rules, matching `PreviousRange` in `backend/internal/stats/scope.go`: rolling and custom ranges of N days get the two spans of N days directly before their first day. A completed calendar unit gets the two units before it. A calendar unit in progress compares its elapsed days only: the same number of days from the start of each of the two units before, cut at the end of that unit.

- [ ] **Step 1: Write the failing tests**

```ts
const at = (iso: string) => new Date(iso);
const XMAS = at('2026-12-25T12:00:00Z');      // a Friday
const prev = (sel: RangeSel, now = XMAS) => previousBounds(sel, 'UTC', now);

it('rolling and custom ranges take the spans directly before', () => {
  expect(prev({ kind: 'rolling', key: '30d' })).toEqual([
    { start: '2026-10-27', end: '2026-11-26' }, { start: '2026-09-27', end: '2026-10-27' }]);
  expect(prev({ kind: 'custom', from: '2026-06-01', to: '2026-06-30' })).toEqual([
    { start: '2026-05-02', end: '2026-06-01' }, { start: '2026-04-02', end: '2026-05-02' }]);
});
it('a completed calendar unit takes the units before', () => {
  expect(prev({ kind: 'calendar', key: 'last_month' })).toEqual([
    { start: '2026-10-01', end: '2026-11-01' }, { start: '2026-09-01', end: '2026-10-01' }]);
});
it('a unit in progress compares its elapsed days', () => {
  expect(prev({ kind: 'calendar', key: 'this_month' })).toEqual([
    { start: '2026-11-01', end: '2026-11-26' }, { start: '2026-10-01', end: '2026-10-26' }]);
  expect(prev({ kind: 'calendar', key: 'this_week' })).toEqual([
    { start: '2026-12-14', end: '2026-12-19' }, { start: '2026-12-07', end: '2026-12-12' }]);
});
it('cuts the elapsed days at the end of a shorter unit', () => {
  expect(prev({ kind: 'calendar', key: 'this_month' }, at('2026-03-31T12:00:00Z'))).toEqual([
    { start: '2026-02-01', end: '2026-03-01' }, { start: '2026-01-01', end: '2026-02-01' }]);
});
it('has no previous period for all time and for 24 hours', () => {
  expect(prev({ kind: 'rolling', key: 'all' })).toBeNull();
  expect(prev({ kind: 'rolling', key: '24h' })).toBeNull();
});
it('draws one- and two-day ranges from the clock', () => {
  const src = (sel: RangeSel, now = XMAS) => ridgeSource(sel, 'UTC', now);
  expect(src({ kind: 'rolling', key: '24h' })).toBe('clock');
  expect(src({ kind: 'custom', from: '2026-12-01', to: '2026-12-01' })).toBe('clock');
  expect(src({ kind: 'calendar', key: 'this_week' }, at('2026-12-21T12:00:00Z'))).toBe('clock');
  expect(src({ kind: 'custom', from: '2026-12-01', to: '2026-12-03' })).toBe('buckets');
  expect(src({ kind: 'rolling', key: '7d' })).toBe('buckets');
});
```

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/periods.test.ts`
Expected: FAIL, module not found.

- [ ] **Step 3: Implement `periods.ts`**

Export `calendarSpan` from `range.ts` if it is needed; do not copy it.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/periods.test.ts src/lib/stores/range.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib
git commit -m "feat(frontend): bounds of the previous periods"
```

---

### Task 4: Overview texts

**Files:**
- Create: `frontend/src/lib/overview.ts`, `frontend/src/lib/overview.test.ts`
- Modify: `frontend/src/lib/stores/shell.ts`, `frontend/src/lib/components/Shell.svelte`, `Shell.test.ts`

**Interfaces:**
- Produces:

```ts
// overview.ts
export type SentencePart = { text: string; strong?: boolean; href?: string };
export type Metric = 'listens' | 'seconds' | 'artists';
export function overviewSentence(weekdays: number[], hours: number[], topArtist: string | null, total: number): SentencePart[];
export function hourText(hour: number): string;                         // 0 → '12 am', 20 → '8 pm'
export function metricText(metric: Metric, value: number): string;      // '103 songs', '1h 12m', '14 artists'
export function busiestLabel(period: string, bucket: Bucket | 'hour', value: number, metric: Metric): { label: string; text: string };
export function headSide(values: number[]): 'left' | 'right';           // side of the headline block
export function quietStretch(hours: number[]): number;                  // first hour of the quietest three hours, wrapping past midnight
export function eyebrow(prefix: string, span: Span | null, today: string): string;   // 'overview · nov 26 – dec 25'
export function sentenceText(parts: SentencePart[]): string;

// stores/shell.ts
export const selectedSpan: Writable<{ span: Span; today: string } | null>;   // written by Shell in own and shared views
```

- [ ] **Step 1: Write the failing tests**

```ts
const week = [3, 2, 4, 1, 6, 30, 8];           // Monday first; Saturday leads
const clock = [4, 2, 1, 0, 0, 0, 1, 3, 8, 14, 19, 22, 18, 16, 15, 17, 24, 31, 45, 58, 66, 52, 38, 21];

it('says when and whom', () => {
  const parts = overviewSentence(week, clock, 'Daft Punk', 100);
  expect(sentenceText(parts)).toBe('Mostly Saturdays, around 8 pm. Mostly Daft Punk.');
  expect(parts.filter((p) => p.strong).map((p) => p.text)).toEqual(['Saturdays', '8 pm', 'Daft Punk']);
});
it('leaves out a clause without data', () => {
  expect(sentenceText(overviewSentence(week, clock, null, 100))).toBe('Mostly Saturdays, around 8 pm.');
  expect(sentenceText(overviewSentence(new Array(7).fill(0), new Array(24).fill(0), 'Daft Punk', 100))).toBe('Mostly Daft Punk.');
  expect(sentenceText(overviewSentence(week, new Array(24).fill(0), null, 100))).toBe('Mostly Saturdays.');
});
it('says so when nothing was played', () => {
  expect(sentenceText(overviewSentence(week, clock, 'Daft Punk', 0))).toBe('Nothing played in this range.');
});
it('names the busiest bucket', () => {
  expect(busiestLabel('2026-12-12T00:00:00', 'day', 103, 'listens')).toEqual({ label: 'Sat, Dec 12', text: 'busiest day · 103 songs' });
  expect(busiestLabel('2026-12-07T00:00:00', 'week', 410, 'listens')).toEqual({ label: 'Dec 7 – Dec 13', text: 'busiest week · 410 songs' });
  expect(busiestLabel('2026-11-01T00:00:00', 'month', 14, 'artists')).toEqual({ label: 'Nov 1 – Nov 30', text: 'busiest month · 14 artists' });
  expect(busiestLabel('20', 'hour', 66, 'listens')).toEqual({ label: '8 pm', text: 'busiest hour · 66 songs' });
});
it('puts the headline where the ridge is low', () => {
  expect(headSide([9, 1, 1, 1])).toBe('right');
  expect(headSide([1, 1, 1, 9])).toBe('left');
  expect(headSide([0, 0, 0, 0])).toBe('left');
});
it('finds the quietest three hours', () => {
  expect(quietStretch(clock)).toBe(3);
  expect(quietStretch([0, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 0, 0])).toBe(22);
});
it('writes the eyebrow in lower case', () => {
  expect(eyebrow('overview', { from: '2026-11-26', to: '2026-12-25' }, '2026-12-25')).toBe('overview · nov 26 – dec 25');
  expect(eyebrow('overview', null, '2026-12-25')).toBe('overview');
});
```

In `Shell.test.ts`: `'publishes the selected span'`: with range `30d` and a history that ends today, `get(selectedSpan)` is `{ span: { from: <today − 29>, to: <today> }, today: <today> }`; in a shared view it is the narrowed range, else the scope.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/overview.test.ts src/lib/components/Shell.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

Weekday names are the full plural ("Saturdays"). `metricText` uses `formatCount` and `formatDuration` from `format.ts`; one song reads "1 song". `Shell` sets `selectedSpan` in an effect from the span it already computes for the strip, and sets it to `null` while the history is not ready.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib && pnpm check`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib
git commit -m "feat(frontend): texts of the Overview head, selected span store"
```

---

### Task 5: Page head

**Files:**
- Create: `frontend/src/lib/components/PageHead.svelte`, `PageHead.test.ts`

**Interfaces:**
- Consumes: `ridge.ts`, `SentencePart`, `smooth` from `strip.ts`, `phone` from `stores/shell.ts`.
- Produces:

```ts
let {
  size = 'title', height, eyebrow, title, statement, unit, sentence = [], meta = [],
  series = null, behind = [], max, marker = null, tip, flip = 'left', accent, loading = false,
  image, side, tools, children
}: {
  size?: 'title' | 'small' | 'hero';
  height?: number;                      // px, for 'small'
  eyebrow: string;
  title?: string;                       // the h1 as a name: 'Artists', 'Daft Punk'
  statement?: string; unit?: string;    // the h1 as a big value with its unit: '1,237' 'songs'
  sentence?: SentencePart[];
  meta?: SentencePart[][];              // the items of the meta line
  series?: number[] | null;             // front ridge; none with fewer than three values
  behind?: number[][];                  // previous periods, nearer first; hero only
  max?: number;                         // scale; defaults to the maximum of series
  marker?: { index: number; label: string; text: string } | null;   // the moon; hero only
  tip?: (index: number) => { label: string; value: string };        // hover; hero only
  flip?: 'left' | 'right';              // side of the headline block; hero only
  accent?: string;                      // CSS colour that replaces --accent inside the head
  loading?: boolean;
  image?: Snippet; side?: Snippet; tools?: Snippet; children?: Snippet;
} = $props();
```

DOM contract: `<header class="page-head" data-size data-flip aria-busy>`; `<p class="eyebrow">`; one `<h1>` holding the title, or the statement and a `<span class="unit">`; `<p class="sentence">` with `<strong>` for strong parts and `<a>` for parts with `href`; `<p class="meta">`; the ridge as `<svg aria-hidden="true">` with one `path.front` and one `path.behind` per previous period; the moon's two text lines as HTML in `.moon-label`, which has class `start` or `end` when the marker is in the first or last fifth of the width and the label would leave the head on that side.

Looks, from the spec's "Page head" and "Overview": the ridge is a 2 px line in `--accent` with the area below in `--ground`, over a vertical gradient from `--hero-top` to `--hero-bottom`. Sizes come from `HERO`, `HERO_PHONE` and `SMALL` in `ridge.ts`. Ridges behind are smoothed with `smooth(values, 2)` and filled with `--ridge-1` (nearer) and `--ridge-2`. The moon is a disc of 22 px radius with a halo of 54 px at 7 % opacity, 70 px above the marked bucket. The hero's number is 128 px, weight 800, tabular figures, with the unit at 21 px; on phones 84 px, stacked above a 180 px ridge with one ridge behind. A `title` head has no gradient and no fixed height. While `loading`, the ridge is dimmed and keeps its last shape. Hover on the hero shows a hairline, a dot on the front ridge and a tooltip with `tip(index)`.

- [ ] **Step 1: Write the failing tests**

- `'a title head has text and no ridge'`: eyebrow, `h1` "History", no `svg`, no `height` in the style.
- `'a small head draws the ridge at its height'`: `size="small" height={350}` and series `[1, 5, 3, 8, 2]`: the header's style has `height: 350px`, `path.front` exists and its `d` starts with `M0,`.
- `'fewer than three values draw no ridge'`: series `[4, 9]`, no `svg`.
- `'the sentence marks values and links'`: parts `[{ text: 'Mostly ' }, { text: 'Saturdays', strong: true }, { text: '. ' }, { text: 'Aug 14', href: '/history?day=2026-08-14' }]` render one `strong` and one link with that `href`.
- `'the hero draws the periods behind and the moon'`: `size="hero"`, series of ten values, `behind` with two series, marker `{ index: 4, label: 'Sat, Dec 12', text: 'busiest day · 103 songs' }`: two `path.behind`, both label lines are in the document, `h1` contains the statement and the unit.
- `'the moon label stays inside at both ends'`: marker index 0 gives `.moon-label.start`, index 9 gives `.moon-label.end`, index 4 neither.
- `'flip and loading are reflected'`: `flip="right"` sets `data-flip="right"`; `loading` sets `aria-busy="true"`.
- `'accent overrides the accent colour'`: `accent="#f38ba8"` puts `--accent: #f38ba8` in the header's style.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/PageHead.test.ts`
Expected: FAIL, component not found.

- [ ] **Step 3: Implement `PageHead.svelte`**

The ridge measures its width with `bind:clientWidth` and falls back to 1224 when that is 0, so jsdom draws something. Take spacing and type sizes from `.hero` and `.head` in the mockup `pages.html`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/components/PageHead.test.ts && pnpm check`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/components/PageHead.svelte frontend/src/lib/components/PageHead.test.ts
git commit -m "feat(frontend): page head with ridge, periods behind and moon"
```

---

### Task 6: Body components

**Files:**
- Create: `AlbumWall.svelte`, `RankList.svelte`, `Rhythm.svelte`, `RecentStrip.svelte` in `frontend/src/lib/components/`, each with a `.test.ts`
- Modify: `frontend/src/lib/listItems.ts` and `listItems.test.ts` (track items carry the cover), `NowPlaying.svelte` and its test (compact variant)

**Interfaces:**
- Consumes: `Cover.svelte`, `ListeningClock.svelte`, `WeekdayChart.svelte`, `ListItem` and the item builders in `listItems.ts`, link helpers in `links.ts`, `hourText`, `quietStretch` from `overview.ts`.
- Produces:

```ts
// AlbumWall.svelte
let { albums, base = '' }: { albums: AlbumCount[]; base?: string } = $props();
// RankList.svelte
let { title, items, href, cover = 30 }: { title: string; items: ListItem[]; href?: string; cover?: number } = $props();
// Rhythm.svelte
let { hours, days, tz = 'UTC' }: { hours: number[]; days: number[]; tz?: string | null } = $props();
// RecentStrip.svelte
let { items, base = '', href, now = new Date() }: { items: RecentItem[]; base?: string; href?: string; now?: Date } = $props();
// NowPlaying.svelte gains
compact?: boolean      // one line with a 34 px cover
```

Album wall: a grid of six columns of 118 px with 118 px rows and 6 px gaps. Grid areas by rank, as `row-start / column-start / row-end / column-end`: `1/1/4/4`, `1/4/3/6`, `3/4/5/6`, `1/6/2/7`, `2/6/3/7`, `3/6/4/7`, `4/6/5/7`, `4/1/5/2`, `4/2/5/3`, `4/3/5/4`. Tiles 1 to 3 show name, artist and plays over a scrim; tiles 4 to 10 show them on hover and focus. Every tile shows its rank and is a link to the album. On phones the grid has three columns, number 1 covers 2×2, the others one cell each. Tile radius 10 px.

- [ ] **Step 1: Write the failing tests**

`AlbumWall.test.ts`:
- `'places ten albums on the grid'`: ten links; the first has `grid-area: 1 / 1 / 4 / 4` in its style, the tenth `4 / 3 / 5 / 4`; ranks 1 to 10 are shown.
- `'keeps the grid with three albums'`: three links, the grid element still has six columns.
- `'shows a placeholder for a missing cover'`: an album with `image_url: null` renders no `img` with an empty `src`.
- `'leaves out listens without an album name'`: an entry with `album: null` renders no tile, and the following album keeps its place in the list order.
- `'names each tile for assistive technology'`: the link's accessible name contains album, artist and plays.

`RankList.test.ts`:
- `'shows rank, name and count, and links each row'`: five items give five rows with ranks 1 to 5, each name a link to the item's `href`.
- `'scales the bars to the first item'`: the first bar is 100 % wide, an item with half the value 50 %.
- `'uses the given cover size'`: `cover={44}` renders covers of 44 px.
- `'links the title when href is set'`.

`listItems.test.ts`: `'track items carry the cover'`: `trackItems([{ track: 'Aerodynamic', artist: 'Daft Punk', count: 6, image_url: 'x.jpg' }], '')[0]` has that image, in the field `albumItems` uses for it.

`Rhythm.test.ts`: with the `clock` and `week` arrays of Task 4, the three facts read "Peak hour 8 pm", "Busiest weekday Saturday" and "Quietest 3 am – 6 am"; with all zeros no facts are shown.

`RecentStrip.test.ts`: twelve items render twelve covers with the track name and a relative time from `formatRelative`; each links to its track; the heading links to `href`; an empty list renders nothing.

`NowPlaying` test: `'the compact variant is one line with a 34 px cover'`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/AlbumWall.test.ts src/lib/components/RankList.test.ts src/lib/components/Rhythm.test.ts src/lib/components/RecentStrip.test.ts src/lib/listItems.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

Take sizes from `.wall`, `.tile`, `.col`, `.rhythm`, `.facts` and `.tape` in the mockup `pages.html`. None of the four components has a card around it. `RecentStrip` is a grid of twelve columns on desktop and scrolls sideways inside its own box on phones.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib && pnpm check`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib
git commit -m "feat(frontend): album wall, rank list, rhythm and recent strip"
```

---

### Task 7: Overview

**Files:**
- Modify: `frontend/src/lib/components/Dashboard.svelte`, `Dashboard.test.ts`, `frontend/tests/e2e/fixtures.ts`, `smoke.spec.ts`, `narrow.spec.ts`, `screens.spec.ts`

**Interfaces:**
- Consumes: Tasks 2 to 6, `loadDetail`, `rangeQuery`, `sharedQuery`, `selectedSpan`, `StatCardDialog`.
- Produces: Overview as the spec's "Overview" section describes it. Props of `Dashboard` stay `{ token?, errorMessage? }`.

Loading, own view: `summary(params, compare)`, `metricsOverTime(q.bucket, params)`, `topArtists(5)`, `topTracks(5)`, `topAlbums(10)`, `clock`, `weekday`, `recent(12)`, `sources`, and, when `ridgeSource` is `'buckets'` and `previousBounds` is not null, `metricsOverTime(q.bucket, …)` for each of the two previous periods. Shared views send the same requests without the previous periods: a share's scope may not contain them. All of it goes through one `loadDetail` call.

Head, with `size="hero"`:

| Prop | Value |
| --- | --- |
| `eyebrow` | `eyebrow('overview', $selectedSpan?.span, today)` |
| `statement`, `unit` | by metric: `formatCount(total_listens)` "songs"; `formatDuration(total_seconds)` "listened"; `formatCount(distinct_artists)` "artists" |
| `sentence` | `overviewSentence(days, hours, first top artist, total_listens)` |
| `meta` | the two metrics that are not selected, the album count, and for own views with a previous value above zero the change, such as "+7 % vs. previous", green when positive and red when negative, with the colours `StatCard` uses today |
| `series` | the selected metric from the buckets; in clock mode the 24 hours, in listens whatever the metric |
| `behind` | the same metric from the two previous periods; a period whose values are all zero is left out; none in clock mode |
| `max` | the largest value of `series` and of the nearer previous period |
| `marker` | `peakIndex(series)` with `busiestLabel`; none without listens |
| `tip` | `formatPeriod(period, bucket)` and `metricText`; the hour in clock mode |
| `flip` | `headSide(series)`, computed when data arrives, not when the metric changes |
| `loading` | true from a range change until its data is applied |
| `tools` | a radio group "Metric" with "songs", "time", "artists", and a button "Stat card" that opens `StatCardDialog` with the data it gets today; hidden without listens |
| children | `<NowPlaying compact>`, the note about listens without a known duration, the import note with its link |

Under the nearer ridge behind, the label "previous 30 days" (the length of the range; "previous month" and so on for calendar ranges) is shown when it fits below the headline block.

Body, in a column of at most 1240 px, sections separated by 44 px: (1) `AlbumWall` next to `RankList` "Top artists" and `RankList` "Top tracks", stacked on phones; (2) `Rhythm`; (3) `RecentStrip` linking to History. Each section has an `h2` of 19 px; the album and list headings link to the full lists.

- [ ] **Step 1: Write the failing tests**

Rewrite `Dashboard.test.ts`. The existing mock data stays; the assertions become:

- `'shows the number, the sentence and the top lists'`: `h1` contains "42" and "songs"; the sentence is in the document; "Daft Punk" and "Aerodynamic" appear as links; "Discovery" is a wall tile.
- `'asks for ten albums and for the two previous periods'`: range `30d`. The calls contain `/stats/top-albums?limit=10`, and two `metrics-over-time` calls with both `start` and `end`.
- `'switches the metric without loading again'`: choosing "time" changes the `h1` to the formatted duration and "listened"; the number of recorded calls is unchanged.
- `'shows the change against the previous period'`: summary 110 with `previous` 100 gives "+10 % vs. previous"; 90 gives "−10 % vs. previous"; a previous value of 0 gives no such text.
- `'says so when nothing was played'`: summary all zero gives "Nothing played in this range.", no `.moon-label`, no "Stat card" button.
- `'draws no ridge behind for a previous period without listens'`: both previous responses are empty arrays, no `path.behind`.
- `'shows the note and no moon for the time metric without durations'`: 42 listens, `total_seconds: 0`, `unknown_duration_listens: 42`, every `seconds` in the buckets 0. After choosing "time" the note about unknown durations is visible and there is no `.moon-label`.
- `'draws a one-day range from the clock'`: range `custom` with one day. At most one `metrics-over-time` call is made, and the moon label says "busiest hour".
- `'a shared view has no change and no previous periods'`: with `token`, no "vs. previous", and exactly one `metrics-over-time` call.
- The tests for the unknown-duration note, the import note, the stale response (stage 1) and the error message stay.

End to end: in `fixtures.ts`, `signedIn` answers the Overview requests with twelve albums, artists and tracks, of which one album, one artist and one track have a name of 70 characters without a space, and covers `null`. `narrow.spec.ts` gains `'Overview does not scroll sideways at 320 and 390 px'`. `smoke.spec.ts` checks at 1440×900 that the `h1`, the sentence and the first row of the wall are inside the viewport without scrolling. `screens.spec.ts` names its Overview shots `overview-…`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/Dashboard.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

Rewrite the template and the derived values of `Dashboard.svelte`; `StatCard`, `AreaTrend`, `TopList` and `RecentList` are no longer imported here and stay in the repository for the detail and list pages until stage 4. The bucket override goes.

- [ ] **Step 4: Run everything**

Run: `cd frontend && pnpm check && pnpm test && pnpm test:e2e`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A frontend
git commit -m "feat(frontend): Overview with hero, album wall and a body without cards"
```

---

### Task 8: Check in the browser, screenshots, pull request

- [ ] **Step 1: Run the whole suite**

Run: `cd backend && CGO_ENABLED=0 go test ./... -count=1`, then `cd frontend && pnpm check && pnpm test && pnpm build && pnpm test:e2e && SCREENS=1 pnpm test:e2e tests/e2e/screens.spec.ts`
Expected: all PASS.

- [ ] **Step 2: Look at the result**

Compare the four Overview screenshots with the mockup `pages.html`. At 1440×900 the number, the sentence, the ridge and the top row of the wall are visible without scrolling. Then run against a backend with data and check: every preset and a calendar range in progress (the ridges behind cover the elapsed days), a one-day range (clock mode), all time (no ridges behind), the three metrics, the hover tooltip, the stat card dialog, a shared link, Latte.

- [ ] **Step 3: Open the pull request**

Push `feat/redesign-overview` and open a pull request against `master`, titled `feat: redesign stage 2, Overview`. The description names what changed for users, including the removed bucket switch and the track covers, and carries the screenshots; if they cannot be uploaded with the tool at hand, say so and name the local path. Do not merge.
