import { describe, it, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { moveScope, scopeBounds, sharedQuery, sharedRange, sharedScope } from './sharedRange';

const LONG = { span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' };
const NOVEMBER = { from: '2026-11-01', to: '2026-11-30' };
const NOVEMBER_PARAMS = { start: '2026-11-01', end: '2026-12-01' };

beforeEach(() => {
  sharedRange.set(null);
  sharedScope.set(null);
});

function record() {
  const seen: unknown[] = [];
  const stop = sharedQuery.subscribe((q) => seen.push(q));
  return { seen, stop };
}

describe('scope bounds', () => {
  it('reads the scope in the share timezone with an exclusive ceiling', () => {
    const info = { floor: '2026-10-31T23:00:00Z', ceiling: '2026-11-30T23:00:00Z', tz: 'Europe/Berlin' };
    expect(scopeBounds(info, new Date('2026-12-25T12:00:00Z'))).toEqual({ first: '2026-11-01', last: '2026-11-30', tz: 'Europe/Berlin' });
  });
  it('ends an open scope today in the share timezone', () => {
    const info = { floor: null, ceiling: null, tz: 'Europe/Berlin' };
    expect(scopeBounds(info, new Date('2026-12-25T23:30:00Z'))).toEqual({ last: '2026-12-26', tz: 'Europe/Berlin' });
  });
});

describe('scope bounds that would end before they start', () => {
  it('ends on the first day when the clock of the server is ahead', () => {
    const info = { floor: '2026-12-26T00:00:00Z', ceiling: null, tz: 'UTC' };
    expect(scopeBounds(info, new Date('2026-12-25T23:59:30Z')))
      .toEqual({ first: '2026-12-26', last: '2026-12-26', tz: 'UTC' });
  });
});

describe('moveScope', () => {
  const week = (from: string, to: string) => ({ span: { from, to }, tz: 'UTC' });

  function moveOn(range: { from: string; to: string } | null, next: ReturnType<typeof week>) {
    sharedScope.set(week('2026-12-19', '2026-12-25'));
    sharedRange.set(range);
    const picks = vi.fn();
    const stop = sharedRange.subscribe(picks);
    moveScope(next);
    stop();
    expect(get(sharedScope)).toEqual(next);
    return { range: get(sharedRange), writes: picks.mock.calls.length - 1 };
  }

  it('cuts the narrowed range to the days the share still has', () => {
    expect(moveOn({ from: '2026-12-19', to: '2026-12-21' }, week('2026-12-20', '2026-12-26')))
      .toEqual({ range: { from: '2026-12-20', to: '2026-12-21' }, writes: 1 });
  });

  it('drops a narrowed range the share has left behind', () => {
    expect(moveOn({ from: '2026-12-19', to: '2026-12-21' }, week('2026-12-22', '2026-12-28')))
      .toEqual({ range: null, writes: 1 });
  });

  it('writes nothing while the range still fits or none is set', () => {
    const range = { from: '2026-12-21', to: '2026-12-23' };
    expect(moveOn(range, week('2026-12-20', '2026-12-26'))).toEqual({ range, writes: 0 });
    expect(moveOn(null, week('2026-12-20', '2026-12-26'))).toEqual({ range: null, writes: 0 });
  });
});

describe('sharedQuery', () => {
  it('buckets a shared view by the narrowed range, else by the scope', () => {
    sharedScope.set(LONG);
    expect(get(sharedQuery)).toEqual({ params: undefined, bucket: 'month', compare: false });
    sharedRange.set(NOVEMBER);
    expect(get(sharedQuery)).toEqual({ params: NOVEMBER_PARAMS, bucket: 'day', compare: false });
  });
  it('uses day buckets while the scope is unknown', () => {
    expect(get(sharedQuery)).toEqual({ params: undefined, bucket: 'day', compare: false });
  });
  it('emits again when the scope turns out to be long', () => {
    const { seen, stop } = record();
    sharedScope.set(LONG);
    expect(seen).toHaveLength(2);
    stop();
  });
  it('hands out new params when a share on screen moves on to another day or timezone', async () => {
    vi.resetModules();
    const { sharedQuery, sharedScope } = await import('./sharedRange');
    const seen: unknown[] = [];
    sharedScope.set(LONG);
    const stop = sharedQuery.subscribe((q) => seen.push(q.params));
    sharedScope.set({ ...LONG });
    expect(seen).toEqual([undefined]);
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-26' }, tz: 'UTC' });
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-26' }, tz: 'Europe/Berlin' });
    expect(seen).toEqual([undefined, {}, {}]);
    expect(seen[2]).not.toBe(seen[1]);
    stop();
  });
  it('asks once for the next share after one moved on to another day', async () => {
    vi.resetModules();
    const { sharedQuery, sharedScope } = await import('./sharedRange');
    const month = (to: string) => ({ span: { from: '2026-12-01', to }, tz: 'UTC' });
    const seen: unknown[] = [];
    sharedScope.set(month('2026-12-25'));
    const stop = sharedQuery.subscribe((q) => seen.push(q.params));
    sharedScope.set(month('2026-12-26'));
    sharedScope.set(null);
    sharedScope.set(month('2026-12-25'));
    expect(seen).toEqual([undefined, {}, undefined]);
    stop();
  });
  it('does not emit again when the scope arrives under a narrowed range', () => {
    sharedRange.set(NOVEMBER);
    const { seen, stop } = record();
    sharedScope.set(LONG);
    sharedRange.set({ ...NOVEMBER });
    expect(seen).toEqual([{ params: NOVEMBER_PARAMS, bucket: 'day', compare: false }]);
    stop();
  });
});
