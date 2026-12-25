# Redesign Stage 3 (Insights) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give Insights a head with the current streak and a ridge, and group its ten stacked sections into three chapters (Time, Taste, Marks) without cards, reachable from the rail.

**Architecture:** The texts of the head are pure functions in `lib/insightsHead.ts`. The existing Insights components keep their data and links and lose their cards; `HabitsSection` is split into `Sessions` and a monthly chart inside `Discoveries`; `Records` is replaced by the head. `InsightsPage.svelte` keeps its loading and gets a new template of `PageHead` and three `Chapter`s. The heatmap is requested for the 365 days that end with the selection and dims the days outside it.

**Tech Stack:** SvelteKit with Svelte 5 runes, TypeScript, vitest with Testing Library, Playwright. No backend change.

**Spec:** `docs/superpowers/specs/2026-12-25-redesign-design.md` (section "Insights", and "Rail" item 4). Mockup: `docs/superpowers/specs/2026-12-25-redesign-mockups/pages.html#page=insights`; it shows fewer blocks than the page has, the spec's lists are complete.

**Branch:** `feat/redesign-insights`, created from `master` after stage 2 is merged.

**Before starting:** check these names from stages 1 and 2 against `master`: `PageHead.svelte` and its props; `SentencePart`, `eyebrow`, `sentenceText` in `lib/overview.ts`; `SMALL` in `lib/ridge.ts`; `ridgeSource` in `lib/periods.ts`; `selectedSpan` in `stores/shell.ts`; `Rail.svelte` with its `sub` prop; `Shell.svelte`; `rangeQuery`, `sharedQuery`. Where a name differs, the code wins.

## Global Constraints

- No new dependencies. JetBrains Mono everywhere. Radii only from the tokens (8, 10, 16 px). No pill shapes, no decorative borders, no second accent colour; "Taste over time" keeps its seven series colours. Gradients only inside the page head.
- Phone below 900 px, desktop from 900 px. Text aligns to a centred column of at most 1240 px.
- `prefers-reduced-motion` turns off every transition this stage adds.
- Phone, Latte and shared views work when the stage is done.
- Every existing Insights block keeps its data and its links. The switch on "Taste over time" and the sort switch on genres stay.
- The bodies of the Year pages do not change.
- Fixtures and screenshots contain no real cover art.
- Everything committed is English. Conventional Commits. Code comments only where the code cannot say it.
- Commands use `pnpm`; where it is not on `PATH`, `corepack pnpm` or the binaries in `frontend/node_modules/.bin` do the same.

## Review Focus

1. A range without listens: every record is `null`. The page still renders, with the title "Insights" and "Nothing played in this range." in the head. Tests in Task 1 and Task 5.
2. A shared view: there are no milestones. Marks shows the albums played through only, and the meta line has no "listens to" item. Tests in Task 1 and Task 5.
3. No listens on this day in earlier years: the block in the head and the list in the Time chapter are both absent. Test in Task 5.
4. A link straight to a chapter, `/insights#taste`: the page scrolls there once the data has arrived. Test in Task 5 (end to end).
5. More than five new tracks: the rest is behind "show all", and the list is short again after the range changes. Test in Task 3.

---

## File Structure

| File | Responsibility |
| --- | --- |
| `frontend/src/lib/insightsHead.ts` | Statement, sentence, meta line, "on this day", heatmap window |
| `frontend/src/lib/components/Chapter.svelte` | A chapter: anchor, heading, subtitle |
| `frontend/src/lib/components/Sessions.svelte` | The session figures, openers and repeat streaks from `HabitsSection` |
| `frontend/src/lib/components/InsightsPage.svelte` | Loading and assembly (rewritten template) |

Deleted: `Records.svelte`, `HabitsSection.svelte`, with their tests.

---

### Task 1: Head texts and heatmap window

**Files:**
- Create: `frontend/src/lib/insightsHead.ts`, `frontend/src/lib/insightsHead.test.ts`

**Interfaces:**
- Consumes: `SentencePart`; `Records`, `Milestones`, `OnThisDayYear`, `StatsParams` from `api/client.ts`; `Span`, `addDays`, `spanDays` from `lib/days.ts`; the date and link helpers `Records.svelte` uses today.
- Produces:

```ts
export function streakStatement(records: Records): { statement: string; unit: string } | null;
export function recordsSentence(records: Records, base: string, tz: string | null): SentencePart[];
export function insightsMeta(records: Records, milestones: Milestones | null): SentencePart[][];
export function latestOnThisDay(years: OnThisDayYear[]): OnThisDayYear | null;   // the most recent year with listens
export function heatmapBounds(span: Span): StatsParams;                          // the 365 days that end with the span
export function heatmapSelection(span: Span): Span | null;                       // null when the span covers 365 days or more
```

- [ ] **Step 1: Write the failing tests**

```ts
const records: Records = {
  longest_streak: { days: 41, start: '2026-03-02', end: '2026-04-11' },
  current_streak: { days: 12, start: '2026-12-14' },
  busiest_day: { date: '2026-08-14', listens: 143 },
  longest_session: { start: '2026-08-14T18:02:00+02:00', listens: 61, seconds: 13400 }
};
const none: Records = { longest_streak: null, current_streak: null, busiest_day: null, longest_session: null };

it('states the current streak, else the longest', () => {
  expect(streakStatement(records)).toEqual({ statement: '12', unit: 'days in a row' });
  expect(streakStatement({ ...records, current_streak: { days: 1, start: '2026-12-25' } })).toEqual({ statement: '1', unit: 'day in a row' });
  expect(streakStatement({ ...records, current_streak: null })).toEqual({ statement: '41', unit: 'days, longest streak' });
  expect(streakStatement(none)).toBeNull();
});
it('tells the longest streak and the busiest day, with a link to that day', () => {
  const parts = recordsSentence(records, '', 'UTC');
  expect(sentenceText(parts)).toMatch(/^Longest streak 41 days, .+\. Busiest day .+ with 143 listens\.$/);
  expect(parts.filter((p) => p.strong).map((p) => p.text)).toEqual(['41 days', '143 listens']);
  expect(parts.find((p) => p.href)?.href).toBe(historyHref('', '2026-08-14'));
});
it('does not repeat the longest streak when it is the statement', () => {
  expect(sentenceText(recordsSentence({ ...records, current_streak: null }, '', 'UTC'))).toMatch(/^Busiest day /);
});
it('says so when nothing was played', () => {
  expect(sentenceText(recordsSentence(none, '', 'UTC'))).toBe('Nothing played in this range.');
});
it('lists the next milestone and the longest session', () => {
  const next = { total: 1237, reached: [], next: { count: 2500, remaining: 1263 } };
  const meta = insightsMeta(records, next).map(sentenceText);
  expect(meta[0]).toBe('1,263 listens to 2,500');
  expect(meta[1]).toMatch(/^longest session .+, 61 listens$/);
  expect(insightsMeta(records, null)).toHaveLength(1);
  expect(insightsMeta(none, null)).toEqual([]);
});
it('picks the most recent year with listens on this day', () => {
  const years = [
    { year: 2025, listens: 0, top_tracks: [] },
    { year: 2023, listens: 12, top_tracks: [{ track: 'Storm', artist: 'Godspeed You! Black Emperor', count: 3 }] },
    { year: 2021, listens: 3, top_tracks: [] }
  ];
  expect(latestOnThisDay(years)?.year).toBe(2023);
  expect(latestOnThisDay([])).toBeNull();
});
it('asks for the year that ends with the selection', () => {
  expect(heatmapBounds({ from: '2026-11-26', to: '2026-12-25' })).toEqual({ start: '2025-12-26', end: '2026-12-26' });
  expect(heatmapBounds({ from: '2021-05-27', to: '2026-12-25' })).toEqual({ start: '2025-12-26', end: '2026-12-26' });
});
it('highlights the selection unless it fills the year', () => {
  expect(heatmapSelection({ from: '2026-11-26', to: '2026-12-25' })).toEqual({ from: '2026-11-26', to: '2026-12-25' });
  expect(heatmapSelection({ from: '2025-12-26', to: '2026-12-25' })).toBeNull();
  expect(heatmapSelection({ from: '2021-05-27', to: '2026-12-25' })).toBeNull();
});
```

Pass the arguments to `historyHref` the way `Records.svelte` calls it today.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/insightsHead.test.ts`
Expected: FAIL, module not found.

- [ ] **Step 3: Implement `insightsHead.ts`**

Dates and durations are formatted with the helpers `Records.svelte` uses, so the wording of dates does not change.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/insightsHead.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/insightsHead.ts frontend/src/lib/insightsHead.test.ts
git commit -m "feat(frontend): texts of the Insights head, heatmap window"
```

---

### Task 2: Heatmap highlight

**Files:**
- Modify: `frontend/src/lib/components/Heatmap.svelte`, `Heatmap.test.ts`

**Interfaces:**
- Produces: `Heatmap` gains the prop `selection?: Span | null`. Days outside it get the class `out` and 55 % of their opacity. Without a selection no cell is dimmed.

- [ ] **Step 1: Write the failing tests**

- `'dims the days outside the selection'`: a heatmap from `2025-12-26` to `2026-12-25` with `selection` `2026-11-26`–`2026-12-25`: the cell of `2026-11-25` has class `out`, the cells of `2026-11-26` and `2026-12-25` do not.
- `'dims nothing without a selection'`: no cell has class `out`.
- The existing tests for the links to History and the cell titles stay.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/Heatmap.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement the prop**

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/components/Heatmap.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/components/Heatmap.svelte frontend/src/lib/components/Heatmap.test.ts
git commit -m "feat(frontend): heatmap highlights the selected range"
```

---

### Task 3: Chapters and blocks without cards

**Files:**
- Create: `frontend/src/lib/components/Chapter.svelte`, `Chapter.test.ts`, `Sessions.svelte`, `Sessions.test.ts`
- Modify: `OnThisDay.svelte`, `Heatmap.svelte`, `HourWeekdayGrid.svelte`, `Genres.svelte`, `Decades.svelte`, `TasteEvolution.svelte`, `Discoveries.svelte`, `AlbumRuns.svelte` and their tests
- Delete: `HabitsSection.svelte` and its test (after `Sessions` and `Discoveries` have taken over its content)

**Interfaces:**
- Produces:

```ts
// Chapter.svelte
let { id, title, subtitle, children }: { id: string; title: string; subtitle: string; children?: Snippet } = $props();
// <section id={id} aria-labelledby> with an h2 of 30 px and the subtitle in dim text

// Sessions.svelte
let { habits, base = '', tz = 'UTC' }: { habits: Habits; base?: string; tz?: string | null } = $props();
// session count, average length, tracks per session, usual openers, repeat streaks

// Discoveries.svelte gains
monthly?: Habits['monthly_discovery'];     // the monthly discovery rate chart from HabitsSection
allTime?: boolean;                         // shows "Pick a range to see discoveries." in place of the lists

// Genres.svelte, Decades.svelte, AlbumRuns.svelte gain
card?: boolean;                            // default true; the Year pages and the album page keep their cards
```

`OnThisDay`, `Heatmap`, `HourWeekdayGrid`, `TasteEvolution` and `Discoveries` are used on Insights only and lose their card for good. Without a card a block is a plain `<section>` with an `h3` of 19 px and no background, border or shadow. `OnThisDay`'s root has `id="on-this-day"`.

`Discoveries` shows new artists as portraits (a 64 px cover, the name, the date first heard), then the new tracks as a list of five rows with their links and a button "show all (N)" for the rest, then rediscoveries, then the monthly rate.

- [ ] **Step 1: Write the failing tests**

- `Chapter.test.ts`: the section has the given `id`, is labelled by its `h2`, and shows the subtitle.
- `Sessions.test.ts`: the cases of `HabitsSection.test.ts` that concern sessions, openers and repeat streaks, moved over with their link assertions.
- `Discoveries.test.ts`:
  - `'lists five new tracks and the rest behind show all'`: eight new tracks. Five rows are visible, the button reads "show all (8)", after a click eight rows are visible.
  - `'is short again after the data changes'`: after expanding, rerender with another list of eight; five rows are visible.
  - `'shows the monthly discovery rate'`: with `monthly` from the fixture, the chart that `HabitsSection` rendered is present.
  - `'shows the hint for all time and still the monthly rate'`: with `allTime`, "Pick a range to see discoveries." is shown, no artist or track list, and the monthly chart.
  - The existing link assertions stay.
- `Genres.test.ts`, `Decades.test.ts`, `AlbumRuns.test.ts`: one test each, `'has no card with card={false}'`: the root has no `glass` class; with the default it has.
- Tests of the other modified components keep passing unchanged apart from selectors that named the card.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components`
Expected: the new tests FAIL.

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib && pnpm check`
Expected: PASS. `InsightsPage` still imports `HabitsSection`; replace that one import with `Sessions` and pass `monthly` to `Discoveries`, so the page keeps working until Task 5.

- [ ] **Step 5: Commit**

```bash
git add -A frontend/src
git commit -m "refactor(frontend): Insights blocks without cards, sessions and discoveries regrouped"
```

---

### Task 4: Milestones as a progress bar

**Files:**
- Modify: `frontend/src/lib/components/Milestones.svelte`, `Milestones.test.ts`

**Interfaces:**
- Produces: `Milestones` keeps its props. It renders a bar from 0 to the next milestone (to the last reached one when there is no next), a mark at every reached milestone, the latest reached one by name with the links it has today, and "N listens to go". No card.

- [ ] **Step 1: Write the failing tests**

- `'shows progress towards the next milestone'`: total 1237, reached 500 and 1000, next 2500. A `role="progressbar"` has `aria-valuenow="1237"` and `aria-valuemax="2500"`; two marks exist; the text "1,263 listens to go" is shown.
- `'names the latest milestone with its links'`: the entry for 1000 shows track and artist as links, with the date; the entry for 500 is reachable in the list of earlier milestones.
- `'ends at the last reached milestone when there is no next one'`: `next: null`. `aria-valuemax` is the last reached count, and no "to go" text is shown.
- `'renders nothing before the first milestone'` if that is what the component does today; otherwise keep today's empty state.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/Milestones.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

The bar is 6 px high on `--surface0` with the filled part in `--accent`; marks are 2 px wide in `--ground`. Radius from the tokens.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/components/Milestones.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/components/Milestones.svelte frontend/src/lib/components/Milestones.test.ts
git commit -m "feat(frontend): milestones as a progress bar"
```

---

### Task 5: Insights page, rail sub-links

**Files:**
- Modify: `frontend/src/lib/components/InsightsPage.svelte`, `InsightsPage.test.ts`, `Shell.svelte`, `Shell.test.ts`, `Rail.svelte`, `Rail.test.ts`, `frontend/tests/e2e/fixtures.ts`, `narrow.spec.ts`, `shell.spec.ts`, `screens.spec.ts`
- Delete: `frontend/src/lib/components/Records.svelte` and its test

**Interfaces:**
- Consumes: Tasks 1 to 4, `PageHead`, `selectedSpan`, `ridgeSource`.
- Produces: Insights as the spec's "Insights" section describes it. `Shell` passes `sub` to `Rail` on the Insights page, own and shared: `#time` "Time", `#taste` "Taste", `#marks` "Marks".

Loading: the requests of today, with two changes. The heatmap is requested with `heatmapBounds($selectedSpan.span)` when the span is known, else with the range's parameters as today. One more request, `metricsOverTime(q.bucket, q.params)`, supplies the ridge; with `ridgeSource` `'clock'` the ridge comes from `clock(q.params)` in its place.

Head, `size="small"` and `height={350}`:

| Prop | Value |
| --- | --- |
| `eyebrow` | `eyebrow('insights', $selectedSpan?.span, today)` |
| `statement`, `unit` | `streakStatement(records)`; when that is `null`, `title="Insights"` |
| `sentence` | `recordsSentence(records, base, tz)` |
| `meta` | `insightsMeta(records, milestones)`; `milestones` is `null` in shared views |
| `series` | listens per bucket, or the 24 hours |
| `side` | for `latestOnThisDay(onThisDay)`: "on this day · 2023", the listen count, the top track, as one link to `#on-this-day`; absent when there is none |

Body:

| Chapter | `id`, subtitle | Blocks, in order |
| --- | --- | --- |
| Time | `time`, "when you listen" | `Heatmap` with `selection={heatmapSelection(span)}`, `HourWeekdayGrid`, `Sessions`, `OnThisDay` (absent without entries) |
| Taste | `taste`, "what you listen to" | `Genres` and `Decades` side by side with `card={false}`, `TasteEvolution`, `Discoveries` with `monthly` and `allTime` |
| Marks | `marks`, "what you reached" | `Milestones` (own views only), `AlbumRuns` with `card={false}` |

The page renders as soon as `records` has arrived; a block whose data is missing is left out. Chapters have a `scroll-margin-top` that clears the phone bar. After the data of a load has been applied and rendered, the page scrolls to the element named by `location.hash`, once per navigation. `Rail` renders `sub` as smaller links under the current section, in the rail and in the sheet.

- [ ] **Step 1: Write the failing tests**

`InsightsPage.test.ts`, with the fixture data the file uses today:

- `'opens with the current streak'`: the `h1` contains "12" and "days in a row"; the sentence names the longest streak; the meta line contains "listens to".
- `'groups the blocks into three chapters'`: regions named "Time", "Taste" and "Marks" exist with ids `time`, `taste`, `marks`; the heatmap is inside Time, the genres inside Taste, the milestones inside Marks.
- `'asks for the heatmap year that ends with the selection'`: with `selectedSpan` set to `2026-11-26`–`2026-12-25`, the `heatmap` call has `start=2025-12-26` and `end=2026-12-26`, and the cell of `2026-11-25` has class `out`.
- `'renders for a range without listens'`: every record `null`, empty lists everywhere. The `h1` is "Insights", the sentence "Nothing played in this range.", and the three chapters exist.
- `'a shared view has no milestones'`: with `token`, no progress bar and no "listens to" in the meta line; the albums played through are in Marks.
- `'hides on this day when there is none'`: with an empty list, the head has no "on this day" and the document has no `#on-this-day`.
- `'links on this day in the head to the list'`: with entries, a link to `#on-this-day` names the most recent year with listens.
- `'keeps the hint for all time'`: range all time shows "Pick a range to see discoveries." and makes no `discoveries` call.

`Rail.test.ts`: `'shows sub-links under the current section'`: on `/insights` with three `sub` entries, three links with the hrefs `#time`, `#taste`, `#marks` follow the Insights link; on `/artists` with the same props they are absent.

`Shell.test.ts`: `'passes the chapters to the rail on Insights'`, for `/insights` and for `/s/tok/insights`.

End to end, in `shell.spec.ts`: `'a link to a chapter scrolls there after loading'`: `signedIn`, `withInsights`, go to `/insights#taste` at 1280×800; the heading "Taste" is in the viewport. `narrow.spec.ts` keeps its Insights checks at 320 and 390 px. `screens.spec.ts` names its Insights shots `insights-…`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/InsightsPage.test.ts src/lib/components/Rail.test.ts src/lib/components/Shell.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run everything**

Run: `cd frontend && pnpm check && pnpm test && pnpm test:e2e`
Expected: PASS. `git grep -n "Records.svelte\|HabitsSection" frontend/src` prints nothing.

- [ ] **Step 5: Commit**

```bash
git add -A frontend
git commit -m "feat(frontend): Insights with head and three chapters"
```

---

### Task 6: Check in the browser, screenshots, pull request

- [ ] **Step 1: Run the whole suite**

Run: `cd frontend && pnpm check && pnpm test && pnpm build && pnpm test:e2e && SCREENS=1 pnpm test:e2e tests/e2e/screens.spec.ts`
Expected: all PASS.

- [ ] **Step 2: Look at the result**

Compare the Insights screenshots with the mockup. Then run against a backend with data and check: every block of the old page is still there with its links (go through the spec's three chapter lists); the heatmap follows the selection when the window is dragged into last year; the rail's three links scroll to the chapters on desktop and from the sheet on a phone; a range without a current streak; all time; a shared link; Latte.

- [ ] **Step 3: Open the pull request**

Push `feat/redesign-insights` and open a pull request against `master`, titled `feat: redesign stage 3, Insights`. The description names what moved where and carries the screenshots; if they cannot be uploaded with the tool at hand, say so and name the local path. Do not merge.
