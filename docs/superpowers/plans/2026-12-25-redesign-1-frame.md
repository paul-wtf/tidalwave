# Redesign Stage 1 (Frame, Rail and Time Strip) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the header bar with a rail on the left frame edge and a time strip on the bottom edge, for signed-in and shared views, while every existing page body keeps working inside the new shell.

**Architecture:** The range logic stays in `stores/range.ts` and gains whole-day rolling ranges, a 90-day key and a mapping between a span of days and a stored selection. The strip's view rules are pure functions in `lib/strip.ts`. `TimeStrip.svelte` is a UI over days that knows nothing about stores; `Shell.svelte` maps the own range store or the shared range onto it and places rail, phone bar, strip and content on the zen frame.

**Tech Stack:** SvelteKit with Svelte 5 runes, TypeScript, hand-written SVG, vitest with Testing Library, Playwright; Go for two small backend changes.

**Spec:** `docs/superpowers/specs/2026-12-25-redesign-design.md` (sections "Frame", "Time strip", "Buckets", "Theme", "Backend changes" 1 and 2, "Kept functions"). Mockup: `docs/superpowers/specs/2026-12-25-redesign-mockups/strip-and-phone.html`.

**Branch:** `feat/redesign-frame`, created from `docs/redesign-design`, so the pull request carries the spec, the mockups and the four stage plans.

## Global Constraints

- No new dependencies. JetBrains Mono everywhere. Radii only from the tokens (8, 10, 16 px). No pill shapes, no decorative borders, no gradients, no second accent colour.
- Breakpoint: phone below 900 px, desktop from 900 px.
- `prefers-reduced-motion` turns off every transition this stage adds.
- Phone, Latte and shared views (`/s/[token]`) work when the stage is done.
- Nothing from the spec's "Kept functions" list disappears.
- The strip never shows a range other than the one the requests use.
- Fixtures and screenshots contain no real cover art.
- Everything committed is English. Conventional Commits. Code comments only where the code cannot say it.
- Commands below use `pnpm`. Where it is not on `PATH`, `corepack pnpm` or the binaries in `frontend/node_modules/.bin` do the same.
- Go tests need a PostgreSQL server, see "Tests" in `backend/README.md`. Playwright needs its browser. Run both where they are available and show the output.

## Review Focus

1. A history shorter than the selected preset (a new account with three days of listens): the strip shows the whole history, the window covers it, nothing divides by zero. Tests in Task 3 and Task 5.
2. The history request fails: the range can still be changed through presets and the readout popover. Test in Task 5.
3. A stored custom range that lies outside the history (dates before the first listen, or after an import was undone): the window is drawn clamped, the stored dates are still what the requests send. Tests in Task 3 and Task 7.
4. A share whose scope is shorter than a preset: that preset is not offered. Test in Task 7.
5. The longest allowed user name (15 characters) and an admin account at 206 px rail width: no overflow in the rail. Test in Task 7 (end to end).

---

## File Structure

Created:

| File | Responsibility |
| --- | --- |
| `frontend/src/lib/days.ts` | Day arithmetic on `YYYY-MM-DD` strings, moved out of `range.ts` |
| `frontend/src/lib/strip.ts` | View rules, labels, geometry and texts of the time strip |
| `frontend/src/lib/sections.ts` | Section lists for own and shared views, current section for a path |
| `frontend/src/lib/stores/history.ts` | Daily listen counts for the strip |
| `frontend/src/lib/stores/shell.ts` | `phone` media query store, `shareOpen`, `accountOpen` |
| `frontend/src/lib/components/TimeStrip.svelte` | The strip: presets, history row, track, window, readout |
| `frontend/src/lib/components/RangePopover.svelte` | 24 hours, calendar ranges, custom dates; from/to only in shared views |
| `frontend/src/lib/components/Rail.svelte` | Brand, search, sections, "your data", foot |
| `frontend/src/lib/components/PhoneBar.svelte` | 54 px top bar and the sheet that holds the rail's content |
| `frontend/src/lib/components/Shell.svelte` | Places rail or phone bar, strip and content; maps stores to the strip |
| `frontend/tests/e2e/shell.spec.ts` | Replaces `header.spec.ts` |

Renamed: `UserMenu.svelte` → `AccountPanel.svelte` (with its test).

Deleted at the end of Task 7: `Header.svelte`, `Nav.svelte`, `RangeSelector.svelte`, `ThemeToggle.svelte`, `TrendWave.svelte`, `lib/wave.ts`, `stores/header.ts`, each with its test, and `tests/e2e/header.spec.ts`.

---

### Task 1: Backend: 90-day share key, moving ranges in whole days

**Files:**
- Modify: `backend/internal/stats/scope.go` (`rollingDays`, `MovingRangeStart`)
- Modify: `backend/internal/httpapi/routes_share.go` (`validMovingRanges`), `backend/internal/httpapi/routes_share_page.go` (`movingLabels`)
- Modify: `backend/openapi.json` (every `range_key` enum), `backend/README.md` where it lists the keys
- Regenerate: `frontend/src/lib/api/schema.d.ts`
- Test: `backend/internal/stats/scope_test.go`, `backend/internal/httpapi/routes_share_test.go`, `backend/internal/httpapi/routes_share_page_test.go`

**Interfaces:**
- Produces: share range key `rolling_90d` with label `Last 90 days`. `MovingRangeStart(key, tz, now)` returns, for the four rolling keys, local midnight of the day N−1 days before today in `tz`.

- [ ] **Step 1: Write the failing tests**

In `scope_test.go`, replace `TestMovingRollingRangesStartFixedSpanBeforeNow` with:

```go
func TestMovingRollingRangesStartAtLocalMidnight(t *testing.T) {
	now := utc(2026, time.November, 12, 9, 30, 0)
	cases := []struct {
		key, tz string
		now     time.Time
		want    time.Time
	}{
		{"rolling_7d", "Europe/Berlin", now, utc(2026, time.November, 5, 23, 0, 0)},
		{"rolling_30d", "Europe/Berlin", now, utc(2026, time.October, 13, 22, 0, 0)},
		{"rolling_90d", "Europe/Berlin", now, utc(2026, time.August, 14, 22, 0, 0)},
		{"rolling_365d", "Europe/Berlin", now, utc(2025, time.November, 12, 23, 0, 0)},
		{"rolling_7d", "UTC", now, utc(2026, time.November, 6, 0, 0, 0)},
		{"rolling_7d", "Europe/Berlin", utc(2026, time.November, 12, 23, 30, 0), utc(2026, time.November, 6, 23, 0, 0)},
	}
	for _, c := range cases {
		if got := MovingRangeStart(c.key, c.tz, c.now); !got.Equal(c.want) {
			t.Errorf("%s in %s at %s: got %s, want %s", c.key, c.tz, c.now, got, c.want)
		}
	}
}
```

In `routes_share_test.go` add `TestCreateShareAcceptsRolling90d`: creating a share with `"range_key": "rolling_90d"` succeeds and the response carries that key. Follow the existing test for `rolling_30d`. In `routes_share_page_test.go` extend the label test so a share with `rolling_90d` renders `Last 90 days`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd backend && CGO_ENABLED=0 go test ./internal/stats/ ./internal/httpapi/ -run 'Moving|Share' -count=1`
Expected: FAIL. The 7-day case reports `2026-11-05 09:30` instead of `23:00`; the 90-day share is rejected.

- [ ] **Step 3: Implement**

`rollingDays` gains `"rolling_90d": 90`. `MovingRangeStart` computes the rolling keys with `time.Date(today.Year(), today.Month(), today.Day()-(days-1), 0, 0, 0, 0, loc)` in the owner's location, like the calendar keys below it. Add the key to `validMovingRanges` and `movingLabels`, and to every `range_key` enum in `openapi.json`. Then `cd frontend && pnpm gen:api`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd backend && CGO_ENABLED=0 go test ./... -count=1`
Expected: PASS, including the OpenAPI route parity tests.

- [ ] **Step 5: Commit**

```bash
git add backend frontend/src/lib/api/schema.d.ts
git commit -m "feat(backend): 90-day share key, moving share ranges in whole days"
```

---

### Task 2: Range store: whole days, 90 days, spans

**Files:**
- Create: `frontend/src/lib/days.ts`, `frontend/src/lib/days.test.ts`
- Modify: `frontend/src/lib/stores/range.ts`, `frontend/src/lib/stores/range.test.ts`
- Modify: `frontend/src/lib/components/ShareManager.test.ts`: the moving keys include 90 days, and a fixed link made from "Last 30 days" now sends `start` alone (the backend ends such a range at the moment of creation), where it sent `range_from` and `range_to` before

**Interfaces:**
- Produces, in `days.ts`:

```ts
export type Span = { from: string; to: string };              // inclusive local days, YYYY-MM-DD
export function addDays(day: string, n: number): string;
export function diffDays(a: string, b: string): number;       // b minus a
export function spanDays(span: Span): number;                 // inclusive count
export function localDate(now: Date, tz: string): string;
export function clampSpan(span: Span, bounds: Span): Span;    // cut to bounds; a span outside collapses onto the nearer end
```

- Produces, in `range.ts` (existing exports keep their names):

```ts
export type RollingKey = '24h' | '7d' | '30d' | '90d' | '365d' | 'all';
export type PresetKey = '7d' | '30d' | '90d' | '365d' | 'all';
export const PRESETS: { key: PresetKey; label: string; days: number | null }[];
// labels in order: '7d', '30d', '90d', '1y', 'all'; days 7, 30, 90, 365, null
export type MovingKey = 'rolling_7d' | 'rolling_30d' | 'rolling_90d' | 'rolling_365d' | 'this_week' | 'this_month' | 'this_year';
export function bucketForDays(days: number): Bucket;          // day up to 92, week up to 644, month beyond
export function bucketFor(sel: RangeSel, tz: string, now: Date, historyDays?: number): Bucket;
export function selectionSpan(sel: RangeSel, tz: string, now: Date, history: Span): Span;
export function selFromSpan(span: Span, today: string): RangeSel;
export function presetSel(key: PresetKey, current: Span, today: string, history: Span): RangeSel;
export function activePreset(sel: RangeSel): PresetKey | null;
export function readoutLines(sel: RangeSel, span: Span, today: string, historyFirst: string): [string, string];
```

- [ ] **Step 1: Write the failing tests**

Add to `range.test.ts` (the existing tests that expect `since` for 7, 30 and 365 days change to the values below):

```ts
const at = (iso: string) => new Date(iso);
const HISTORY = { from: '2021-05-27', to: '2026-12-25' };
const XMAS = at('2026-12-25T12:00:00Z');

describe('rolling ranges in whole days', () => {
  it('start today minus N−1 days in the user timezone', () => {
    const now = at('2026-11-06T12:00:00Z');
    expect(toParams({ kind: 'rolling', key: '7d' }, BERLIN, now)).toEqual({ start: '2026-10-31' });
    expect(toParams({ kind: 'rolling', key: '30d' }, BERLIN, now)).toEqual({ start: '2026-10-08' });
    expect(toParams({ kind: 'rolling', key: '90d' }, BERLIN, now)).toEqual({ start: '2026-08-09' });
    expect(toParams({ kind: 'rolling', key: '365d' }, BERLIN, now)).toEqual({ start: '2025-11-07' });
  });
  it('follow the local date across a day boundary', () => {
    expect(toParams({ kind: 'rolling', key: '7d' }, BERLIN, at('2026-11-06T23:30:00Z'))).toEqual({ start: '2026-11-01' });
    expect(toParams({ kind: 'rolling', key: '7d' }, 'America/Los_Angeles', at('2026-11-07T03:00:00Z'))).toEqual({ start: '2026-10-31' });
  });
  it('24 hours stays a span of hours', () => {
    expect(toParams({ kind: 'rolling', key: '24h' }, BERLIN, at('2026-11-06T12:00:00Z'))).toEqual({ since: '2026-11-05T12:00:00.000Z' });
  });
});

describe('buckets', () => {
  it('has three tiers', () => {
    expect([92, 93, 644, 645].map(bucketForDays)).toEqual(['day', 'week', 'week', 'month']);
  });
  it('uses the history length for all time', () => {
    const all = { kind: 'rolling', key: 'all' } as const;
    expect(bucketFor(all, 'UTC', XMAS)).toBe('month');
    expect(bucketFor(all, 'UTC', XMAS, 60)).toBe('day');
    expect(bucketFor({ kind: 'rolling', key: '365d' }, 'UTC', XMAS)).toBe('week');
  });
});

describe('selection as a span of days', () => {
  const span = (sel: RangeSel, history = HISTORY) => selectionSpan(sel, 'UTC', XMAS, history);
  it('covers each kind of range', () => {
    expect(span({ kind: 'rolling', key: '30d' })).toEqual({ from: '2026-11-26', to: '2026-12-25' });
    expect(span({ kind: 'rolling', key: 'all' })).toEqual(HISTORY);
    expect(span({ kind: 'rolling', key: '24h' })).toEqual({ from: '2026-12-24', to: '2026-12-25' });
    expect(span({ kind: 'calendar', key: 'last_month' })).toEqual({ from: '2026-11-01', to: '2026-11-30' });
    expect(span({ kind: 'calendar', key: 'this_month' })).toEqual({ from: '2026-12-01', to: '2026-12-25' });
    expect(span({ kind: 'custom', from: '2024-10-27', to: '2025-01-24' })).toEqual({ from: '2024-10-27', to: '2025-01-24' });
  });
  it('stops a rolling range at the start of a short history', () => {
    expect(span({ kind: 'rolling', key: '365d' }, { from: '2026-06-09', to: '2026-12-25' }))
      .toEqual({ from: '2026-06-09', to: '2026-12-25' });
  });
});

describe('span back to a selection', () => {
  const today = '2026-12-25';
  it('snaps to a rolling range when it ends today with a preset length', () => {
    expect(selFromSpan({ from: '2026-11-26', to: today }, today)).toEqual({ kind: 'rolling', key: '30d' });
    expect(selFromSpan({ from: '2026-12-19', to: today }, today)).toEqual({ kind: 'rolling', key: '7d' });
  });
  it('is custom otherwise', () => {
    expect(selFromSpan({ from: '2026-11-25', to: '2026-12-24' }, today)).toEqual({ kind: 'custom', from: '2026-11-25', to: '2026-12-24' });
    expect(selFromSpan({ from: today, to: today }, today)).toEqual({ kind: 'custom', from: today, to: today });
  });
  it('a preset pressed at the present stays rolling even with a short history', () => {
    const short = { from: '2026-06-09', to: today };
    expect(presetSel('365d', short, today, short)).toEqual({ kind: 'rolling', key: '365d' });
  });
  it('a preset pressed in the past keeps the end date', () => {
    expect(presetSel('7d', { from: '2026-06-01', to: '2026-06-30' }, today, HISTORY))
      .toEqual({ kind: 'custom', from: '2026-06-24', to: '2026-06-30' });
    expect(presetSel('90d', { from: '2021-06-01', to: '2021-06-30' }, today, HISTORY))
      .toEqual({ kind: 'custom', from: '2021-05-27', to: '2021-06-30' });
    expect(presetSel('all', { from: '2026-06-01', to: '2026-06-30' }, today, HISTORY)).toEqual({ kind: 'rolling', key: 'all' });
  });
  it('knows which preset is pressed', () => {
    expect(activePreset({ kind: 'rolling', key: '90d' })).toBe('90d');
    expect(activePreset({ kind: 'rolling', key: '24h' })).toBeNull();
    expect(activePreset({ kind: 'calendar', key: 'this_month' })).toBeNull();
  });
});

describe('readout', () => {
  const today = '2026-12-25';
  it('names the span and the range', () => {
    expect(readoutLines({ kind: 'rolling', key: '30d' }, { from: '2026-11-26', to: today }, today, '2021-05-27'))
      .toEqual(['Nov 26 – Dec 25', 'Last 30 days']);
    expect(readoutLines({ kind: 'custom', from: '2024-10-27', to: '2025-01-24' }, { from: '2024-10-27', to: '2025-01-24' }, today, '2021-05-27'))
      .toEqual(['Oct 27, 2024 – Jan 24, 2025', '90 days selected']);
    expect(readoutLines({ kind: 'rolling', key: 'all' }, HISTORY, today, '2021-05-27'))
      .toEqual(['All time', 'since May 27, 2021']);
  });
});

describe('moving keys', () => {
  it('include 90 days', () => {
    expect(movingKey({ kind: 'rolling', key: '90d' })).toBe('rolling_90d');
    expect(movingLabel('rolling_90d')).toBe('Last 90 days');
  });
});
```

`days.test.ts`: `addDays('2026-03-01', -1) === '2026-02-28'`, `diffDays('2026-11-26', '2026-12-25') === 29`, `spanDays({ from: '2026-11-26', to: '2026-12-25' }) === 30`, `clampSpan({ from: '2020-01-01', to: '2020-01-31' }, HISTORY)` equals `{ from: '2021-05-27', to: '2021-05-27' }`, and a span that overlaps the start is cut to it.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/days.test.ts src/lib/stores/range.test.ts`
Expected: FAIL, `days.ts` does not exist and the new exports are missing.

- [ ] **Step 3: Implement**

Move `parseYmd`, `fmtYmd`, `addDays`, `diffDays` and `localDate` from `range.ts` to `days.ts` and import them back. `ROLLING` gains `{ key: '90d', label: 'Last 90 days' }` between 30 and 365 days. `toParams` returns `{ start: addDays(today, -(N - 1)) }` for 7, 30, 90 and 365 days and keeps `since` for 24 hours. `selectionSpan` for 24 hours runs from the local day of `now − 24 h` to today; for calendar ranges from the span's start to the day before its end, or to today when it has no end. The date span in `readoutLines` shows years on both ends when either end is outside the current year. A single day reads `1 day selected`. `rangeQuery` is rewired in Task 4.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib && pnpm check`
Expected: PASS, no type errors.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib
git commit -m "feat(frontend): rolling ranges in whole days, 90-day range, span mapping"
```

---

### Task 3: Strip rules

**Files:**
- Create: `frontend/src/lib/strip.ts`, `frontend/src/lib/strip.test.ts`

**Interfaces:**
- Consumes: `Span`, `addDays`, `diffDays`, `spanDays` from `days.ts`.
- Produces:

```ts
export function smooth(values: number[], radius: number): number[];     // centred mean, window cut at the ends
export function viewLength(selDays: number, historyDays: number): number; // 12 × selection, at least 84, at most the history
export function centreView(sel: Span, length: number, history: Span): Span;
export function keepInside(view: Span, sel: Span, history: Span): Span;  // moves the view only as far as needed
export function moveSpan(sel: Span, delta: number, history: Span): Span; // keeps the length, clamps to the history
export function centreOn(day: string, length: number, history: Span): Span;
export function resizeSpan(sel: Span, days: number, history: Span): Span; // keeps the end date
export function xOf(day: string, width: number, view: Span): number;     // left edge of the day
export function dayAt(x: number, width: number, view: Span): string;     // clamped to the view
export function stripLabels(view: Span): { day: string; text: string; year: boolean }[];
export function yearMarks(history: Span): { day: string; text: string }[];
export function spanText(span: Span, today: string): string;             // 'Nov 26 – Dec 25'
export function ariaText(span: Span, today: string): string;             // 'Nov 26 to Dec 25, 30 days'
```

Label rule for `stripLabels`, by view length: up to 120 days the 1st and 15th of each month (`Nov 1`, `Nov 15`); up to 400 days the 1st of each month (`Nov`); up to 1200 days the 1st of January, April, July and October (`Apr`); beyond that January 1 only. In every tier January 1 reads as the year (`2026`) with `year: true`.

- [ ] **Step 1: Write the failing tests**

```ts
const HISTORY = { from: '2021-05-27', to: '2026-12-25' };   // 2039 days
const WEEK = { from: '2026-12-19', to: '2026-12-25' };

it('view length is twelve selections between 84 days and the history', () => {
  expect(viewLength(7, 2039)).toBe(84);
  expect(viewLength(30, 2039)).toBe(360);
  expect(viewLength(90, 2039)).toBe(1080);
  expect(viewLength(365, 2039)).toBe(2039);
  expect(viewLength(7, 3)).toBe(3);
});
it('centres the view on the selection and clamps it to the history', () => {
  expect(centreView(WEEK, 84, HISTORY)).toEqual({ from: '2026-10-03', to: '2026-12-25' });
});
it('moves the view only as far as the selection needs', () => {
  const view = { from: '2026-10-03', to: '2026-12-25' };
  expect(keepInside(view, { from: '2026-09-20', to: '2026-09-26' }, HISTORY)).toEqual({ from: '2026-09-20', to: '2026-12-12' });
  expect(keepInside(view, WEEK, HISTORY)).toEqual(view);
});
it('moves a selection by days without leaving the history', () => {
  expect(moveSpan(WEEK, -3, HISTORY)).toEqual({ from: '2026-12-16', to: '2026-12-22' });
  expect(moveSpan(WEEK, 3, HISTORY)).toEqual(WEEK);
  expect(moveSpan({ from: '2021-05-28', to: '2021-06-03' }, -30, HISTORY)).toEqual({ from: '2021-05-27', to: '2021-06-02' });
});
it('centres a selection on a day', () => {
  expect(centreOn('2026-06-15', 7, HISTORY)).toEqual({ from: '2026-06-12', to: '2026-06-18' });
  expect(centreOn('2026-12-25', 7, HISTORY)).toEqual(WEEK);
});
it('resizes from the end date', () => {
  expect(resizeSpan({ from: '2026-06-01', to: '2026-06-30' }, 7, HISTORY)).toEqual({ from: '2026-06-24', to: '2026-06-30' });
  expect(resizeSpan({ from: '2021-06-01', to: '2021-06-30' }, 90, HISTORY)).toEqual({ from: '2021-05-27', to: '2021-06-30' });
});
it('maps days to pixels and back', () => {
  const view = { from: '2026-10-03', to: '2026-12-25' };       // 84 days on 840 px
  expect(xOf('2026-10-03', 840, view)).toBe(0);
  expect(xOf('2026-12-26', 840, view)).toBe(840);
  expect(dayAt(0, 840, view)).toBe('2026-10-03');
  expect(dayAt(839, 840, view)).toBe('2026-12-25');
  expect(dayAt(-50, 840, view)).toBe('2026-10-03');
  expect(dayAt(10, 0, view)).toBe('2026-10-03');
});
it('labels a twelve-week view on the 1st and 15th', () => {
  expect(stripLabels({ from: '2026-10-03', to: '2026-12-25' }).map((l) => l.text))
    .toEqual(['Oct 15', 'Nov 1', 'Nov 15', 'Dec 1', 'Dec 15']);
});
it('labels a year view by month and marks the year', () => {
  const labels = stripLabels({ from: '2025-12-31', to: '2026-12-25' });
  expect(labels[0]).toEqual({ day: '2026-01-01', text: '2026', year: true });
  expect(labels[1]).toEqual({ day: '2026-02-01', text: 'Feb', year: false });
  expect(labels).toHaveLength(12);
});
it('marks the start and every January in the history row', () => {
  expect(yearMarks(HISTORY).map((m) => m.text)).toEqual(['2021', '2022', '2023', '2024', '2025', '2026']);
  expect(yearMarks(HISTORY)[0].day).toBe('2021-05-27');
});
it('writes spans with years only outside the current year', () => {
  expect(spanText({ from: '2026-11-26', to: '2026-12-25' }, '2026-12-25')).toBe('Nov 26 – Dec 25');
  expect(spanText({ from: '2024-10-27', to: '2025-01-24' }, '2026-12-25')).toBe('Oct 27, 2024 – Jan 24, 2025');
  expect(ariaText({ from: '2026-11-26', to: '2026-12-25' }, '2026-12-25')).toBe('Nov 26 to Dec 25, 30 days');
});
it('smooths with a window cut at the ends', () => {
  expect(smooth([0, 0, 9, 0, 0], 1)).toEqual([0, 3, 3, 3, 0]);
  expect(smooth([], 2)).toEqual([]);
});
it('survives a history of three days', () => {
  const tiny = { from: '2026-12-23', to: '2026-12-25' };
  expect(centreView(tiny, viewLength(7, 3), tiny)).toEqual(tiny);
  expect(moveSpan(tiny, -1, tiny)).toEqual(tiny);
});
```

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/strip.test.ts`
Expected: FAIL, module not found.

- [ ] **Step 3: Implement `strip.ts`**

Format dates with `Intl.DateTimeFormat('en-US', { timeZone: 'UTC', … })` on the day at UTC midnight, so the output does not depend on the machine's timezone. `readoutLines` in `range.ts` uses `spanText` from here.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/strip.test.ts src/lib/stores/range.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/strip.ts frontend/src/lib/strip.test.ts frontend/src/lib/stores/range.ts
git commit -m "feat(frontend): view rules and labels for the time strip"
```

---

### Task 4: History store, shared scope, range queries

**Files:**
- Create: `frontend/src/lib/stores/history.ts`, `frontend/src/lib/stores/history.test.ts`, `frontend/src/lib/stores/sharedRange.test.ts`
- Modify: `frontend/src/lib/stores/sharedRange.ts`, `frontend/src/lib/stores/range.ts`, `frontend/src/lib/stores/range.test.ts`

**Interfaces:**
- Consumes: Task 2 (`bucketFor`, `bucketForDays`, `Span`).
- Produces:

```ts
// history.ts
export type HistoryState =
  | { state: 'loading' } | { state: 'empty' } | { state: 'unavailable' }
  | { state: 'ready'; span: Span; counts: number[] };      // counts[i] belongs to addDays(span.from, i)
export const history: Readable<HistoryState>;
export function historyFrom(points: HistoryPoint[], bounds: { first?: string; last: string }): HistoryState;
export async function loadHistory(token: string | undefined, bounds: { first?: string; last: string }): Promise<void>;

// sharedRange.ts (existing exports stay)
export type SharedScope = { span: Span; tz: string };
export const sharedScope: Writable<SharedScope | null>;
export function scopeBounds(info: ScopeInfo, now: Date): { first?: string; last: string; tz: string };
export type PageQuery = { params: StatsParams | undefined; bucket: Bucket; compare: boolean };
export const sharedQuery: Readable<PageQuery>;

// range.ts
export const rangeQuery: Readable<PageQuery>;              // params is never undefined here
```

- [ ] **Step 1: Write the failing tests**

```ts
// history.test.ts
it('fills days without listens with zero up to the last day', () => {
  const points = [{ period: '2026-12-20T00:00:00', count: 3 }, { period: '2026-12-23T00:00:00', count: 5 }];
  expect(historyFrom(points, { last: '2026-12-25' })).toEqual({
    state: 'ready', span: { from: '2026-12-20', to: '2026-12-25' }, counts: [3, 0, 0, 5, 0, 0]
  });
});
it('starts at the given first day', () => {
  const got = historyFrom([{ period: '2026-12-23T00:00:00', count: 5 }], { first: '2026-12-21', last: '2026-12-25' });
  expect(got).toMatchObject({ span: { from: '2026-12-21', to: '2026-12-25' }, counts: [0, 0, 5, 0, 0] });
});
it('is empty without listens', () => {
  expect(historyFrom([], { last: '2026-12-25' })).toEqual({ state: 'empty' });
});
it('becomes unavailable when the request fails', async () => {
  mockApi({});                                              // every route answers 404
  await loadHistory(undefined, { last: '2026-12-25' });
  expect(get(history)).toEqual({ state: 'unavailable' });
});

// sharedRange.test.ts
it('reads the scope in the share timezone with an exclusive ceiling', () => {
  const info = { floor: '2026-10-31T23:00:00Z', ceiling: '2026-11-30T23:00:00Z', tz: 'Europe/Berlin' };
  expect(scopeBounds(info, new Date('2026-12-25T12:00:00Z'))).toEqual({ first: '2026-11-01', last: '2026-11-30', tz: 'Europe/Berlin' });
});
it('ends an open scope today in the share timezone', () => {
  const info = { floor: null, ceiling: null, tz: 'Europe/Berlin' };
  expect(scopeBounds(info, new Date('2026-12-25T23:30:00Z'))).toEqual({ last: '2026-12-26', tz: 'Europe/Berlin' });
});
it('buckets a shared view by the narrowed range, else by the scope', () => {
  sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
  sharedRange.set(null);
  expect(get(sharedQuery)).toEqual({ params: undefined, bucket: 'month', compare: false });
  sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
  expect(get(sharedQuery)).toEqual({ params: { start: '2026-11-01', end: '2026-12-01' }, bucket: 'day', compare: false });
});

// range.test.ts
it('rangeQuery does not emit again when the history loads and nothing changes', async () => {
  range.set({ kind: 'rolling', key: '30d' });
  const seen: unknown[] = [];
  const stop = rangeQuery.subscribe((q) => seen.push(q));
  mockApi({ '/stats/history': [{ period: '2021-05-27T00:00:00', count: 1 }] });
  await loadHistory(undefined, { last: '2026-12-25' });
  expect(seen).toHaveLength(1);
  stop();
});
it('rangeQuery uses day buckets for all time over a short history', async () => {
  range.set({ kind: 'rolling', key: 'all' });
  mockApi({ '/stats/history': [{ period: '2026-11-01T00:00:00', count: 1 }] });
  await loadHistory(undefined, { last: '2026-12-25' });
  expect(get(rangeQuery).bucket).toBe('day');
});
```

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/stores`
Expected: FAIL, `history.ts` and the new exports are missing.

- [ ] **Step 3: Implement**

`loadHistory` calls `statsApi(token).history('day')` without range parameters and sets `unavailable` on any error. A newer call wins over an older one that resolves later. `rangeQuery` derives from `range`, `auth` and `history` and calls `set` only when selection, timezone or bucket differ from the last emitted value. `sharedQuery` uses `bucketForDays` on the narrowed range, else on the scope, and `'day'` while the scope is unknown; it emits under the same rule.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib && pnpm check`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/stores
git commit -m "feat(frontend): history store, shared scope in days, change-only range queries"
```

---

### Task 5: Time strip and range popover

**Files:**
- Create: `frontend/src/lib/components/TimeStrip.svelte`, `TimeStrip.test.ts`, `RangePopover.svelte`, `RangePopover.test.ts`

**Interfaces:**
- Consumes: Tasks 2 to 4.
- Produces:

```ts
// TimeStrip.svelte
let { history, span, today, presets, active, lines, oncommit, onpreset, popover, folded = false, onunfold }: {
  history: HistoryState;
  span: Span | null;                    // the selection in days; null hides the window
  today: string;
  presets: PresetKey[];
  active: PresetKey | null;
  lines: [string, string];
  oncommit: (span: Span) => void;
  onpreset: (key: PresetKey) => void;
  popover: Snippet<[() => void]>;       // receives a function that closes it
  folded?: boolean;                     // phone: one row with presets and dates
  onunfold?: () => void;
} = $props();

// RangePopover.svelte
let { mode, bounds, onclose }: { mode: 'own' | 'shared'; bounds?: Span; onclose: () => void } = $props();
```

DOM contract, which the tests and `Shell` rely on:

- Root: `<section aria-label="Time range">`.
- Presets: one `<button aria-pressed>` each, text from `PRESETS`.
- Window: `role="slider"`, `aria-label="Selected range"`, `tabindex="0"`, `aria-valuetext` from `ariaText`, `aria-valuemin="0"`, `aria-valuemax` the last day index of the history, `aria-valuenow` the index of the first selected day.
- Readout: a `<button aria-haspopup="dialog" aria-expanded>` with the two lines. The popover is a `role="dialog"` named "Range".
- History row and track are `aria-hidden`; they are pointer targets only.

Behaviour, from the spec's "Time strip": sizes (history row 18 px, strip 56 px, pan zone 18 px), drag, click, history-row jump, keyboard, commit on pointer release and 250 ms after the last key. While the pointer is held in a pan zone the view shifts one day every 40 ms, more for views over 400 days (`ceil(viewDays / 400)` days per tick). The view is component state: when `viewLength` changes it is `centreView`, otherwise `keepInside`. Both rows share the scale `max(smooth(counts, 2))`. States `loading` and `unavailable` draw a flat line and no window, with presets and readout enabled. State `empty` draws a flat line, disables the presets and shows "No listens yet" as the readout.

- [ ] **Step 1: Write the failing tests**

`TimeStrip.test.ts`, with `vi.useFakeTimers()` and this base:

```ts
const HISTORY = { state: 'ready', span: { from: '2021-05-27', to: '2026-12-25' }, counts: new Array(2039).fill(1) } as const;
const MONTH = { from: '2026-11-26', to: '2026-12-25' };
// props: history HISTORY, span MONTH, today '2026-12-25', presets all five, active '30d',
// lines ['Nov 26 – Dec 25', 'Last 30 days'], oncommit and onpreset as vi.fn()
```

- `'ArrowLeft moves one day and commits 250 ms after the last key'`: focus the slider, press ArrowLeft twice 100 ms apart. `aria-valuetext` is `Nov 24 to Dec 23, 30 days`. `oncommit` has not been called. After 250 ms it was called once with `{ from: '2026-11-24', to: '2026-12-23' }`.
- `'Shift+ArrowLeft moves by the selection length'`: commits `{ from: '2026-10-27', to: '2026-11-25' }`.
- `'Home and End go to the ends of the history'`: Home commits `{ from: '2021-05-27', to: '2021-06-25' }`, End after it commits `MONTH`.
- `'ArrowRight at the end of the history does not commit'`.
- `'presets report their key and show the pressed one'`: `30d` has `aria-pressed="true"`; clicking `90d` calls `onpreset('90d')`.
- `'an empty history disables the presets'`: with `{ state: 'empty' }` every preset is disabled, "No listens yet" is shown, there is no slider.
- `'a failed history keeps presets and readout usable'`: with `{ state: 'unavailable' }` there is no slider, presets are enabled, clicking the readout opens the dialog.
- `'a history of three days shows one window over all of it'`: history `2026-12-23` to `2026-12-25`, span the same; the slider exists with `aria-valuemax="2"` and ArrowLeft does not commit.
- `'the readout opens the popover and Escape closes it'`.

`RangePopover.test.ts` takes over the cases of `RangeSelector.test.ts` for the calendar ranges and custom dates, plus:

- `'Last 24 hours sets the rolling range and closes'`.
- `'shared mode offers only dates and clamps them to the bounds'`: bounds `2026-11-01` to `2026-11-30`, applying `2026-10-20` to `2026-11-10` sets `sharedRange` to `{ from: '2026-11-01', to: '2026-11-10' }`; Reset sets it to `null`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/TimeStrip.test.ts src/lib/components/RangePopover.test.ts`
Expected: FAIL, components not found.

- [ ] **Step 3: Implement both components**

Take sizes, colours and the funnel from the mockup's `.tide`. The track measures its width with `bind:clientWidth`; with a width of 0 (jsdom) the keyboard and the presets still work. Use pointer events with `setPointerCapture`. `RangePopover` takes its logic from `RangeSelector.svelte`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib/components/TimeStrip.test.ts src/lib/components/RangePopover.test.ts && pnpm check`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/components/TimeStrip.svelte frontend/src/lib/components/TimeStrip.test.ts frontend/src/lib/components/RangePopover.svelte frontend/src/lib/components/RangePopover.test.ts
git commit -m "feat(frontend): time strip and range popover"
```

---

### Task 6: Rail, account panel, share panel

**Files:**
- Create: `frontend/src/lib/sections.ts`, `sections.test.ts`, `frontend/src/lib/stores/shell.ts`, `frontend/src/lib/components/Rail.svelte`, `Rail.test.ts`
- Rename: `UserMenu.svelte` → `AccountPanel.svelte`, `UserMenu.test.ts` → `AccountPanel.test.ts`
- Modify: `ShareManager.svelte`, `ShareManager.test.ts`, `Search.svelte`, `Search.test.ts`

**Interfaces:**
- Produces:

```ts
// sections.ts
export type RailLink = { href: string; label: string; section?: boolean };
export function ownSections(admin: boolean): RailLink[];   // Overview, Artists, Tracks, Albums, Insights, Year, Compare, History, then Admin
export const DATA_LINKS: RailLink[];                       // Import, Scrobbling, Spellings
export function sharedSections(token: string, latestYear: number | null): RailLink[];
export function currentSection(links: RailLink[], path: string): RailLink | undefined;

// stores/shell.ts
export const PHONE = '(max-width: 899px)';
export const phone: Readable<boolean>;
export const shareOpen: Writable<boolean>;
export const accountOpen: Writable<boolean>;

// Rail.svelte
let { links, data = [], sub = [], user = null, token, sheet = false, onnavigate }: {
  links: RailLink[]; data?: RailLink[];
  sub?: { href: string; label: string }[];                 // links under the current section; used from stage 3
  user?: { username: string } | null;
  token?: string;                                          // shared view: no "your data", no account
  sheet?: boolean;                                         // inside the phone sheet: adds "Log out" to the foot
  onnavigate?: () => void;
} = $props();
```

`currentSection` matches as `Nav.svelte` does today and also maps detail pages to their list: `/artist` to Artists, `/album` to Albums, `/track` to Tracks, `/genre` to Insights, with the share prefix in shared views.

- [ ] **Step 1: Write the failing tests**

`sections.test.ts`:

```ts
const own = [...ownSections(true), ...DATA_LINKS];
it.each([
  ['/', 'Overview'], ['/year/2025', 'Year'], ['/compare/invite/abc', 'Compare'],
  ['/artist', 'Artists'], ['/genre', 'Insights'], ['/spellings', 'Spellings'], ['/admin', 'Admin']
])('%s belongs to %s', (path, label) => expect(currentSection(own, path)?.label).toBe(label));
it('leaves Admin out for other users', () => expect(ownSections(false).some((l) => l.label === 'Admin')).toBe(false));
it('builds the shared sections with the latest year', () => {
  expect(sharedSections('tok', 2026).map((l) => l.href))
    .toEqual(['/s/tok', '/s/tok/artists', '/s/tok/tracks', '/s/tok/albums', '/s/tok/insights', '/s/tok/history', '/s/tok/year/2026']);
  expect(currentSection(sharedSections('tok', 2026), '/s/tok/artist')?.label).toBe('Artists');
});
```

`Rail.test.ts`:

- `'marks the current section'`: on `/artists` the link "Artists" has `aria-current="page"` and no other link has it.
- `'shows Admin, your data and the account for an admin'`: links Admin, Import, Scrobbling and Spellings, a button "Share links", a button with the user name, a button labelled "Toggle theme".
- `'opens the share panel and the account panel'`: the two buttons set `shareOpen` and `accountOpen` to `true`.
- `'the shared variant has no account and no data links'`: with `token`, none of Import, "Share links" or a user button exist; the theme toggle does.
- `'the sheet variant offers Log out and reports navigation'`: with `sheet`, "Log out" exists; clicking a link calls `onnavigate`.

`AccountPanel.test.ts`: the cases of `UserMenu.test.ts` for rename, timezone, export, weekly report, log out and delete account stay. Assertions about the links Spellings, Import, Scrobbling, "Share links" and the theme entry are removed, and one test asserts those links are absent. The panel renders while `accountOpen` is true; Escape and a click outside close it.

`ShareManager.test.ts`: the panel renders while `shareOpen` is true and has no toggle button of its own. `Search.test.ts`: existing cases stay.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/sections.test.ts src/lib/components/Rail.test.ts src/lib/components/AccountPanel.test.ts src/lib/components/ShareManager.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement**

Rail order and looks follow the spec's "Rail" and the mockup: the current section on `--surface0` with a mauve marker, the group heading "your data" in dim lower case. The theme toggle moves into the rail foot from `ThemeToggle.svelte`. `AccountPanel` and `ShareManager` drop every use of `compactHeader` and their own trigger buttons. `Search` gets a prop `placement: 'rail' | 'sheet'` (default `'rail'`): in the rail its results open to the right of the rail, in the sheet below the field. `stores/header.ts` stays until Task 7.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm exec vitest run src/lib && pnpm check`
Expected: PASS. `(app)/+layout.svelte` still imports `UserMenu`; point that import at `AccountPanel` so the check passes, the layout is rebuilt in Task 7.

- [ ] **Step 5: Commit**

```bash
git add frontend/src
git commit -m "feat(frontend): rail, account panel and share panel without the header"
```

---

### Task 7: Shell: frame, phone bar, layouts

**Files:**
- Create: `frontend/src/lib/components/Shell.svelte`, `Shell.test.ts`, `PhoneBar.svelte`, `frontend/tests/e2e/shell.spec.ts`
- Modify: `frontend/src/lib/theme/tokens.css`, `frontend/src/routes/+layout.svelte`, `frontend/src/routes/(app)/+layout.svelte`, `frontend/src/routes/s/[token]/+layout.svelte`, `frontend/src/lib/components/ListeningClock.svelte`, `Dashboard.svelte`, `ImportPage.svelte`, `frontend/tests/e2e/fixtures.ts`, `smoke.spec.ts`, `narrow.spec.ts`, `frontend/src/routes/layout.config.test.ts`, `frontend/src/routes/s/shared-layout.test.ts`
- Delete: the files listed under "File Structure"

**Interfaces:**
- Consumes: everything above.
- Produces:

```ts
// Shell.svelte
let { links, data = [], user = null, token, children }: {
  links: RailLink[]; data?: RailLink[];
  user?: { username: string } | null;
  token?: string;
  children?: Snippet;
} = $props();
```

Tokens added to `tokens.css`:

| Token | Mocha | Latte |
| --- | --- | --- |
| `--ground` | `#0d0d15` | `#eff1f5` |
| `--hero-top` | `#11111b` | `#dce0e8` |
| `--hero-bottom` | `#161626` | `#e6e9ef` |
| `--ridge-1` | `#1b2031` | `#d3d8e2` |
| `--ridge-2` | `#21263c` | `#c9cfdc` |

and, theme-independent: `--rail-w: 206px`, `--strip-h: 96px`, `--bar-h: 54px`, and `--viewport-top`, `--viewport-right`, `--viewport-bottom`, `--viewport-left`, each defaulting to `var(--frame)`. The `max-width: 999px` override of `--bar-h` goes.

Frame: `.zen-frame` in `routes/+layout.svelte` takes its four border widths from the four `--viewport-*` tokens. `Shell` sets them with `:global(:root:has(.shell))`, the way `Header.svelte` did for the top edge. From 900 px: left `--rail-w`, bottom `--strip-h`. Below 900 px: top `--bar-h`, left and right `6px`, bottom `112px`, or `44px` while the strip is folded. Rail, phone bar and strip are fixed, on `--mantle`, at `z-index: 61`; sheet, popovers and panels at 70; dialogs stay above both. Content is `<main>` with padding equal to the four frame widths, `min-height: 100vh` and `background: var(--ground)`. The body wallpaper stays and shows only where no shell is rendered.

Strip wiring in `Shell`:

| | Own view | Shared view |
| --- | --- | --- |
| history | `loadHistory(undefined, { last: today })` once the user is known | `scope()` → `scopeBounds` → `loadHistory(token, bounds)`; `sharedScope` is set from the loaded history span and the scope's timezone |
| `span` | `clampSpan(selectionSpan($range, tz, now, history.span), history.span)` | `$sharedRange ?? scope span` |
| `presets` | all five | those with `days` up to the scope length, and `all` |
| `active` | `activePreset($range)` | `'all'` while `sharedRange` is `null`, else `null` |
| `lines` | `readoutLines(…)` | `[spanText(span, today), 'N days selected']`, or `'Whole shared range'` as second line |
| `oncommit` | `range.set(selFromSpan(span, today))` | `sharedRange.set(span)`, or `null` when it equals the scope |
| `onpreset` | `range.set(presetSel(key, span, today, history.span))` | `all` clears; a length sets `resizeSpan(span, days, scope span)` |
| popover | `<RangePopover mode="own">` | `<RangePopover mode="shared" bounds={scope span}>` |

`span` is `null` while the history is not `ready`.

Phone: `PhoneBar` shows the brand, a "Search" button and a button with the label of `currentSection`. Either button opens the sheet, a `role="dialog"` named "Navigation" that renders `<Rail sheet>`; "Search" also focuses the field. The button again, a link, Escape or a tap outside closes it and returns focus to the button. The page behind does not scroll while it is open. The strip folds after the page was scrolled down by 24 px and unfolds after 24 px up, at the top of the page, or on tap.

Other changes in this task: `ListeningClock` fills its segments with `var(--accent)`, and the comments that reserve sky for the clock go, in `ListeningClock.svelte` and `tokens.css`. `Dashboard` drops `TrendWave`. `ImportPage` calls `loadHistory` again whenever a job changes to `done` or `undone`. The shared layout loses the "Filter range" button and panel; its `$effect` that resets `sharedRange` on a token change stays and also resets `sharedScope`.

- [ ] **Step 1: Write the failing tests**

`Shell.test.ts` (mock `/stats/history`, `/auth/me` as the other component tests do):

- `'writes a rolling range when the window ends today'`: range `30d`, history to today; pressing ArrowLeft then ArrowRight on the slider and waiting 250 ms leaves `range` at `{ kind: 'rolling', key: '30d' }`. ArrowLeft alone makes it `custom` with both dates one day earlier.
- `'draws a stored range outside the history clamped, and keeps the stored dates'`: range `custom 2019-01-01 to 2019-01-31`, history from `2021-05-27`. The slider's `aria-valuenow` is `0`; `get(range)` is unchanged.
- `'offers a share only the presets its scope can hold'`: `token` set, scope 20 days long. Buttons `7d` and `all` exist, `30d`, `90d` and `1y` do not.
- `'narrows a shared view and clears it with all'`: ArrowLeft on a 7-day selection sets `sharedRange`; `all` sets it to `null`.

`tests/e2e/fixtures.ts` gains `withHistory(page, days = 400)`, which answers `**/stats/history*` with one point per day ending today, and `shared(page, token)`, which answers `/shared/<token>/…` for scope, years, history and the Overview requests. `signedIn` calls `withHistory`.

`tests/e2e/shell.spec.ts`:

```ts
const WIDTHS = [320, 390, 768, 1024, 1280, 1440];
const LONGEST_USERNAME = 'abcdefghijklmno';
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
const overflow = (page: Page, sel: string) => page.locator(sel).evaluate((e) => e.scrollWidth - e.clientWidth);

for (const theme of ['mocha', 'latte']) for (const width of WIDTHS) {
  test(`the shell fits ${width}px in ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    await signedIn(page, { theme, username: LONGEST_USERNAME, admin: true });
    await page.goto('/');
    await expect(page.getByRole('region', { name: 'Time range' })).toBeVisible();
    expect(await sideways(page)).toBe(0);
    const sections = page.getByRole('navigation', { name: 'Sections' });
    if (width >= 900) {
      await expect(sections.getByRole('link', { name: 'Admin' })).toBeVisible();
      await expect(page.getByRole('link', { name: 'Import' })).toBeVisible();
      await expect(page.getByRole('button', { name: LONGEST_USERNAME })).toBeVisible();
      expect(await overflow(page, '.rail')).toBe(0);
    } else {
      await expect(sections).toBeHidden();
      await page.getByRole('button', { name: 'Overview' }).click();
      const sheet = page.getByRole('dialog', { name: 'Navigation' });
      await expect(sheet.getByRole('link', { name: 'Spellings' })).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(sheet).toBeHidden();
      await expect(page.getByRole('button', { name: 'Overview' })).toBeFocused();
    }
  });
}
```

and three more tests at 1280 px:

- `'moving the window with the keyboard changes the range of the next requests'`: focus the slider, press ArrowLeft, and wait for a request to `/stats/summary` whose query has `start` equal to today minus 30 days and `end` equal to today, both as local dates in `Europe/Berlin`.
- `'dragging the window changes the range of the next requests'`: press the mouse on the middle of the slider, move 120 px left in steps, release. The next `/stats/summary` request has an `end` parameter, and its `start` is earlier than the one of the first request.
- `'a shared view has the strip and a rail without account'`: on `/s/tok` there is no "Import" link and no user button; ArrowLeft on the slider leads to a request under `/shared/tok/` with `start` and `end`.

`smoke.spec.ts` and `narrow.spec.ts` keep their checks; where they found the header or the range `<select>`, they use the rail or the strip.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components/Shell.test.ts && pnpm test:e2e tests/e2e/shell.spec.ts`
Expected: FAIL, no `Shell`, no region "Time range".

- [ ] **Step 3: Implement**

Build `Shell` and `PhoneBar`, change the tokens and the frame, and move both layouts onto `Shell`: `(app)/+layout.svelte` renders `<Shell links={ownSections(admin)} data={DATA_LINKS} user={$auth.user}>` around the banner and the page when a user is signed in, and keeps "Loading…", the invite note and `Landing` outside it. `s/[token]/+layout.svelte` renders `<Shell token links={sharedSections(token, latestYear)}>`. `ShareManager` and `AccountPanel` are rendered once inside `Shell` for own views. Then delete the files listed under "File Structure" and adapt `.dashboard` in `tokens.css` (its top padding no longer has to clear a header).

- [ ] **Step 4: Run everything**

Run: `cd frontend && pnpm check && pnpm test && pnpm test:e2e`
Expected: PASS. `git grep -n "compactHeader\|TrendWave\|RangeSelector\|stores/header" frontend/src frontend/tests` prints nothing.

- [ ] **Step 5: Commit**

```bash
git add -A frontend
git commit -m "feat(frontend): shell with rail, phone bar and time strip on the zen frame"
```

---

### Task 8: Pages follow the range

**Files:**
- Modify: `Dashboard.svelte`, `TopPage.svelte`, `HistoryPage.svelte`, `InsightsPage.svelte`, `ArtistPage.svelte`, `AlbumPage.svelte`, `TrackPage.svelte`, `GenrePage.svelte`, `ArtistRace.svelte`, `Search.svelte` in `frontend/src/lib/components/`, and the test next to each

**Interfaces:**
- Consumes: `rangeQuery`, `sharedQuery`, `PageQuery`, `loadDetail`.
- Produces: every one of these components reads its range through one line, `const q = $derived(token == null ? $rangeQuery : $sharedQuery)`, and sends `q.params` and `q.bucket`. No component reads `sharedRangeParams` directly any more.

- [ ] **Step 1: Write the failing tests**

- In `ArtistPage.test.ts`, `AlbumPage.test.ts`, `TrackPage.test.ts`, `GenrePage.test.ts`, `ArtistRace.test.ts` and `Search.test.ts` (create a file where none exists), one test each, `'a shared view sends the narrowed range'`: set `sharedScope` to `2026-01-01`–`2026-12-25` and `sharedRange` to `2026-11-01`–`2026-11-30`, render with `token: 't'` (for Search: type a query and let the debounce pass), then every recorded call to a stats endpoint contains `start=2026-11-01` and `end=2026-12-01`.
- In `Dashboard.test.ts` and `TopPage.test.ts`, `'ignores a response that arrives after a newer request'`: stub `fetch` so the requests of the first range resolve only after those of the second (summary totals 111 and 222, top artist "Old" and "New"). Render, change `range` to another preset, resolve the second batch, then the first. The page shows 222 or "New" and never 111 or "Old" afterwards.
- In `TopPage.test.ts`, `'a shared view asks for the bucket of its range'`: with the stores as above the `metrics-over-time` call has `bucket=day`; with `sharedRange` `null` and a scope of three years it has `bucket=month`.

- [ ] **Step 2: Run them and see them fail**

Run: `cd frontend && pnpm exec vitest run src/lib/components`
Expected: the new tests FAIL; shared detail pages send no `start`, the stale response wins.

- [ ] **Step 3: Implement**

`Dashboard` and `TopPage` load through `loadDetail`, whose returned function is the effect's cleanup. Their `sources` follow-up request is guarded the same way. The bucket override on the old trend charts stays in this stage and resets when `q` changes.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd frontend && pnpm check && pnpm test`
Expected: PASS. `git grep -n sharedRangeParams frontend/src/lib/components` prints nothing.

- [ ] **Step 5: Commit**

```bash
git add frontend/src
git commit -m "fix(frontend): shared pages follow the narrowed range, stale responses are dropped"
```

---

### Task 9: Check in the browser, screenshots, pull request

**Files:**
- Create: `frontend/tests/e2e/screens.spec.ts`

- [ ] **Step 1: Add the screenshot spec**

It is skipped unless `SCREENS` is set. For `/`, `/insights` and `/artists`, at 1440×900 and 390×844, in Mocha and Latte, against the fixtures, it saves `test-results/screens/frame-<page>-<width>-<theme>.png`. Later stages add their pages to it.

- [ ] **Step 2: Run the whole suite**

Run: `cd backend && CGO_ENABLED=0 go test ./... -count=1`, then `cd frontend && pnpm check && pnpm test && pnpm build && pnpm test:e2e && SCREENS=1 pnpm test:e2e tests/e2e/screens.spec.ts`
Expected: all PASS, twelve screenshots.

- [ ] **Step 3: Look at the result**

Open the twelve screenshots. Check against the mockup `strip-and-phone.html`: rail and strip sit on the frame edges, the four concave corners are at the corners of the content, nothing is hidden behind the strip at the end of a page, the Latte tokens read as intended (the spec asks for a look at them in this pull request). Then run the app against a backend with data (`pnpm dev` proxies to `127.0.0.1:8080`) and drag the window, pan at both ends, click in the history row, use every preset, the popover's calendar ranges and custom dates, and a share link with a narrowed range. Fix what is off and rerun Step 2.

- [ ] **Step 4: Open the pull request**

Push `feat/redesign-frame` and open a pull request against `master`, titled `feat: redesign stage 1, frame with rail and time strip`. The description lists what changed for users (the rail, the strip, whole-day rolling ranges, the 90-day range; no function was removed in this stage), the Latte token values that need a look, and the screenshots. If the tool at hand cannot upload images, say so in the description and name the local path. Do not merge.
