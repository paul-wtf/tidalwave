import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';
import {
  toParams, bucketFor, bucketForDays, rangeLabel, range, rangeQuery, movingKey, movingLabel,
  selectionSpan, selFromSpan, presetSel, activePreset, readoutLines, PRESETS, type RangeSel
} from './range';
import { auth } from './auth';
import { loadHistory } from './history';
import { refreshNow } from './now';
import { mockApi } from '../test/mockApi';
import type { StatsParams } from '#lib/api/client.ts';

const BERLIN = 'Europe/Berlin';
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

describe('presets', () => {
  it('are the five lengths of the strip', () => {
    expect(PRESETS.map((p) => [p.label, p.days]))
      .toEqual([['7d', 7], ['30d', 30], ['90d', 90], ['1y', 365], ['all', null]]);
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
  it('leaves a custom range outside the history unclamped', () => {
    expect(span({ kind: 'custom', from: '2020-01-01', to: '2020-01-31' }))
      .toEqual({ from: '2020-01-01', to: '2020-01-31' });
  });
  it('counts from the local date when UTC is still on the previous day', () => {
    const now = at('2026-12-25T23:30:00Z');
    const history = { from: '2021-05-27', to: '2026-12-26' };
    expect(selectionSpan({ kind: 'rolling', key: '7d' }, BERLIN, now, history))
      .toEqual({ from: '2026-12-20', to: '2026-12-26' });
    expect(selectionSpan({ kind: 'rolling', key: '24h' }, BERLIN, now, history))
      .toEqual({ from: '2026-12-25', to: '2026-12-26' });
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
  it('shows both years when one end is in another year', () => {
    expect(readoutLines({ kind: 'calendar', key: 'this_week' }, { from: '2025-12-29', to: '2026-01-02' }, '2026-01-02', '2021-05-27'))
      .toEqual(['Dec 29, 2025 – Jan 2, 2026', 'This week']);
  });
  it('counts a single day in the singular', () => {
    expect(readoutLines({ kind: 'custom', from: today, to: today }, { from: today, to: today }, today, '2021-05-27')[1])
      .toBe('1 day selected');
  });
});

describe('moving keys', () => {
  it('include 90 days', () => {
    expect(movingKey({ kind: 'rolling', key: '90d' })).toBe('rolling_90d');
    expect(movingLabel('rolling_90d')).toBe('Last 90 days');
  });
});

describe('toParams', () => {
  it('this_month resolves the local month start', () => {
    expect(toParams({ kind: 'calendar', key: 'this_month' }, BERLIN, new Date('2026-11-06T12:00:00Z')))
      .toEqual({ start: '2026-11-01', calendar: 'month' });
  });

  it('last_week starts on Monday and ends the following Monday', () => {
    expect(toParams({ kind: 'calendar', key: 'last_week' }, BERLIN, new Date('2026-11-06T12:00:00Z')))
      .toEqual({ start: '2026-10-26', end: '2026-11-02', calendar: 'week' });
  });

  it('this_week on a Sunday still starts on the preceding Monday', () => {
    expect(toParams({ kind: 'calendar', key: 'this_week' }, 'UTC', new Date('2026-11-08T12:00:00Z')))
      .toEqual({ start: '2026-11-02', calendar: 'week' });
  });

  it('this_year uses the local date, not the UTC date', () => {
    expect(toParams({ kind: 'calendar', key: 'this_year' }, BERLIN, new Date('2026-12-31T23:30:00Z')))
      .toEqual({ start: '2027-01-01', calendar: 'year' });
  });

  it('this_year west of UTC uses the local date', () => {
    expect(toParams({ kind: 'calendar', key: 'this_year' }, 'America/Los_Angeles', new Date('2027-01-01T03:00:00Z')))
      .toEqual({ start: '2026-01-01', calendar: 'year' });
  });

  it('last_month across a year boundary', () => {
    expect(toParams({ kind: 'calendar', key: 'last_month' }, 'UTC', new Date('2026-01-15T12:00:00Z')))
      .toEqual({ start: '2025-12-01', end: '2026-01-01', calendar: 'month' });
  });

  it('last_year', () => {
    expect(toParams({ kind: 'calendar', key: 'last_year' }, 'UTC', new Date('2026-06-15T12:00:00Z')))
      .toEqual({ start: '2025-01-01', end: '2026-01-01', calendar: 'year' });
  });

  it('custom makes the end exclusive', () => {
    expect(toParams({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' }, BERLIN, new Date()))
      .toEqual({ start: '2026-10-01', end: '2026-11-01' });
  });

  it('all time sends nothing', () => {
    const now = new Date('2026-11-06T12:00:00Z');
    expect(toParams({ kind: 'rolling', key: 'all' }, 'UTC', now)).toEqual({});
  });
});

describe('bucketFor', () => {
  const now = new Date('2026-11-06T12:00:00Z');
  it('picks the bucket from the length of the range', () => {
    expect(bucketFor({ kind: 'rolling', key: '24h' }, 'UTC', now)).toBe('day');
    expect(bucketFor({ kind: 'rolling', key: '30d' }, 'UTC', now)).toBe('day');
    expect(bucketFor({ kind: 'rolling', key: '365d' }, 'UTC', now)).toBe('week');
    expect(bucketFor({ kind: 'rolling', key: 'all' }, 'UTC', now)).toBe('month');
    expect(bucketFor({ kind: 'calendar', key: 'this_month' }, 'UTC', now)).toBe('day');
    expect(bucketFor({ kind: 'calendar', key: 'last_year' }, 'UTC', now)).toBe('week');
    expect(bucketFor({ kind: 'custom', from: '2026-01-01', to: '2026-04-02' }, 'UTC', now)).toBe('day');
    expect(bucketFor({ kind: 'custom', from: '2026-01-01', to: '2026-04-03' }, 'UTC', now)).toBe('week');
  });
});

describe('rangeLabel', () => {
  it('names each kind', () => {
    expect(rangeLabel({ kind: 'rolling', key: '24h' })).toBe('Last 24 hours');
    expect(rangeLabel({ kind: 'calendar', key: 'last_week' })).toBe('Last week');
  });
});

describe('range persistence', () => {
  beforeEach(() => {
    localStorage.clear();
    vi.resetModules();
  });

  it.each([
    ['day', '24h'], ['week', '7d'], ['month', '30d'], ['year', '365d'], ['all', 'all']
  ])('maps legacy %s to %s', async (legacy, key) => {
    localStorage.setItem('tw-range', legacy);
    const { range } = await import('./range');
    let value: unknown;
    range.subscribe((v) => (value = v))();
    expect(value).toEqual({ kind: 'rolling', key });
  });

  it('falls back to the default for a corrupt custom range', async () => {
    localStorage.setItem('tw-range-v2', JSON.stringify({ kind: 'custom', from: 'x', to: '2026-01-01' }));
    const { range } = await import('./range');
    let value: unknown;
    range.subscribe((v) => (value = v))();
    expect(value).toEqual({ kind: 'rolling', key: '30d' });
  });

  it('prefers the v2 key', async () => {
    localStorage.setItem('tw-range', 'month');
    localStorage.setItem('tw-range-v2', JSON.stringify({ kind: 'calendar', key: 'this_year' }));
    const { range } = await import('./range');
    let value: unknown;
    range.subscribe((v) => (value = v))();
    expect(value).toEqual({ kind: 'calendar', key: 'this_year' });
  });

  it('defaults to 30d', async () => {
    const { range } = await import('./range');
    let value: unknown;
    range.subscribe((v) => (value = v))();
    expect(value).toEqual({ kind: 'rolling', key: '30d' });
  });
});

describe('rangeQuery', () => {
  const user = (timezone: string | null) => ({
    username: 'a', is_admin: false, timezone, tidal_user_id: '1'
  });

  it('compare is false only for all time', () => {
    range.set({ kind: 'rolling', key: 'all' });
    expect(get(rangeQuery).compare).toBe(false);
    range.set({ kind: 'rolling', key: '7d' });
    expect(get(rangeQuery).compare).toBe(true);
    range.set({ kind: 'calendar', key: 'this_month' });
    expect(get(rangeQuery).compare).toBe(true);
  });

  it('uses the user timezone, UTC when missing, and re-emits on change', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-31T23:30:00Z'));
    try {
      range.set({ kind: 'calendar', key: 'this_year' });
      auth.set({ user: null, loading: false });
      expect(get(rangeQuery).params.start).toBe('2026-01-01');
      const seen: (string | undefined)[] = [];
      const unsub = rangeQuery.subscribe((q) => seen.push(q.params.start));
      auth.set({ user: user('Europe/Berlin'), loading: false });
      auth.set({ user: user('America/Los_Angeles'), loading: false });
      unsub();
      expect(seen).toEqual(['2026-01-01', '2027-01-01', '2026-01-01']);
    } finally {
      vi.useRealTimers();
    }
  });

  describe('over "all time", where the params stay empty', () => {
    let seen: StatsParams[];
    let stop: () => void;
    beforeEach(() => {
      vi.useFakeTimers();
      vi.setSystemTime(new Date('2026-12-25T12:00:00Z'));
      auth.set({ user: user('Europe/Berlin'), loading: false });
      range.set({ kind: 'rolling', key: 'all' });
      seen = [];
      stop = rangeQuery.subscribe((q) => seen.push(q.params));
    });
    afterEach(() => {
      stop();
      vi.useRealTimers();
    });

    it('hands out a new params object for a new timezone', () => {
      auth.set({ user: user('America/Los_Angeles'), loading: false });
      expect(seen).toHaveLength(2);
      expect(seen[1]).not.toBe(seen[0]);
    });

    it('hands out a new params object for a new day', () => {
      vi.advanceTimersByTime(24 * 3_600_000);
      refreshNow();
      expect(seen).toHaveLength(2);
      expect(seen[1]).not.toBe(seen[0]);
    });
  });

  it('computes fresh values for each first subscriber', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-25T12:00:00Z'));
    try {
      range.set({ kind: 'rolling', key: '24h' });
      expect(get(rangeQuery).params.since).toBe('2026-12-24T12:00:00.000Z');
      vi.advanceTimersByTime(3_600_000);
      expect(get(rangeQuery).params.since).toBe('2026-12-24T13:00:00.000Z');
    } finally {
      vi.useRealTimers();
    }
  });

  describe('when now is refreshed under a page change', () => {
    const HOUR = 3_600_000;
    beforeEach(() => {
      vi.useFakeTimers();
      vi.setSystemTime(new Date('2026-12-25T12:00:00Z'));
      auth.set({ user: user('Europe/Berlin'), loading: false });
    });
    afterEach(() => vi.useRealTimers());

    // The new page subscribes before the old one leaves, so the count never drops to zero.
    function changePage<T>(read: (q: { params: StatsParams }) => T) {
      const leave = rangeQuery.subscribe(() => {});
      const seen: T[] = [];
      const stop = rangeQuery.subscribe((q) => seen.push(read(q)));
      leave();
      return { seen, stop };
    }

    it('sends a new since for the last 24 hours, once', () => {
      range.set({ kind: 'rolling', key: '24h' });
      const { seen, stop } = changePage((q) => q.params.since);
      vi.advanceTimersByTime(HOUR);
      refreshNow();
      refreshNow();
      expect(seen).toEqual(['2026-12-24T12:00:00.000Z', '2026-12-24T13:00:00.000Z']);
      expect(get(rangeQuery).params.since).toBe('2026-12-24T13:00:00.000Z');
      stop();
    });

    it('sends a new start only after midnight in the user timezone', () => {
      range.set({ kind: 'rolling', key: '30d' });
      const { seen, stop } = changePage((q) => q.params.start);
      vi.advanceTimersByTime(10 * HOUR);
      refreshNow();
      expect(seen).toEqual(['2026-11-26']);
      vi.advanceTimersByTime(1.5 * HOUR);
      refreshNow();
      vi.advanceTimersByTime(HOUR);
      refreshNow();
      expect(seen).toEqual(['2026-11-26', '2026-11-27']);
      stop();
    });

    it('reloads a calendar range after midnight although its start stays', () => {
      range.set({ kind: 'calendar', key: 'this_month' });
      const { seen, stop } = changePage((q) => q.params.start);
      vi.advanceTimersByTime(11.5 * HOUR);
      refreshNow();
      expect(seen).toEqual(['2026-12-01', '2026-12-01']);
      stop();
    });

    it('counts the last 24 hours from the moment they are picked on a page left open', () => {
      range.set({ kind: 'rolling', key: '30d' });
      const seen: (string | undefined)[] = [];
      const stop = rangeQuery.subscribe((q) => seen.push(q.params.since));
      vi.advanceTimersByTime(3 * HOUR);
      range.set({ kind: 'rolling', key: '24h' });
      expect(seen).toEqual([undefined, '2026-12-24T15:00:00.000Z']);
      stop();
    });

    it('counts a range picked after midnight from the new day', () => {
      range.set({ kind: 'rolling', key: '30d' });
      const seen: (string | undefined)[] = [];
      const stop = rangeQuery.subscribe((q) => seen.push(q.params.start));
      vi.advanceTimersByTime(20 * HOUR);
      range.set({ kind: 'rolling', key: '7d' });
      expect(seen).toEqual(['2026-11-26', '2026-12-20']);
      stop();
    });

    it('ignores a refresh within 60 seconds', () => {
      range.set({ kind: 'rolling', key: '24h' });
      const { seen, stop } = changePage((q) => q.params.since);
      vi.advanceTimersByTime(59_000);
      refreshNow();
      expect(seen).toHaveLength(1);
      stop();
    });
  });

  it('over "all time" moves from month to day buckets once, and not again on a reload', async () => {
    vi.resetModules();
    const { range, rangeQuery } = await import('./range');
    const { loadHistory } = await import('./history');
    range.set({ kind: 'rolling', key: 'all' });
    mockApi({ '/stats/history': [{ period: '2026-11-01T00:00:00', count: 1 }] });
    const seen: string[] = [];
    const stop = rangeQuery.subscribe((q) => seen.push(q.bucket));
    await loadHistory(undefined, { last: '2026-12-25' });
    await loadHistory(undefined, { last: '2026-12-25' });
    expect(seen).toEqual(['month', 'day']);
    stop();
  });

  it('hands out the same params object while only the bucket changes', async () => {
    vi.resetModules();
    const { range, rangeQuery } = await import('./range');
    const { loadHistory } = await import('./history');
    range.set({ kind: 'rolling', key: 'all' });
    mockApi({ '/stats/history': [{ period: '2026-11-01T00:00:00', count: 1 }] });
    const seen: { params: StatsParams; bucket: string }[] = [];
    const stop = rangeQuery.subscribe((q) => seen.push(q));
    await loadHistory(undefined, { last: '2026-12-25' });
    expect(seen.map((q) => q.bucket)).toEqual(['month', 'day']);
    expect(seen[1].params).toBe(seen[0].params);
    range.set({ kind: 'rolling', key: '7d' });
    expect(seen.at(-1)!.params).not.toBe(seen[0].params);
    stop();
  });

  it('does not emit again when the history loads and nothing changes', async () => {
    range.set({ kind: 'rolling', key: '30d' });
    const seen: unknown[] = [];
    const stop = rangeQuery.subscribe((q) => seen.push(q));
    mockApi({ '/stats/history': [{ period: '2021-05-27T00:00:00', count: 1 }] });
    await loadHistory(undefined, { last: '2026-12-25' });
    expect(seen).toHaveLength(1);
    stop();
  });

  it('uses day buckets for all time over a short history', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    mockApi({ '/stats/history': [{ period: '2026-11-01T00:00:00', count: 1 }] });
    await loadHistory(undefined, { last: '2026-12-25' });
    expect(get(rangeQuery).bucket).toBe('day');
  });
});
