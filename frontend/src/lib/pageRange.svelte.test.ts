import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { pageRange } from './pageRange.svelte';
import { auth } from './stores/auth';
import { clearHistory } from './stores/history';
import { range } from './stores/range';
import { sharedRange, sharedScope } from './stores/sharedRange';
import { selectedSpan } from './stores/shell';

const SEPTEMBER = { from: '2026-09-01', to: '2026-09-30' };
const OCTOBER = { from: '2026-10-01', to: '2026-10-31' };
const AUCKLAND = { span: SEPTEMBER, tz: 'Pacific/Auckland' };

let stop = () => {};

/** The effect keeps the stores subscribed, as a page on screen does. */
function open(token?: string) {
  let page!: ReturnType<typeof pageRange>;
  stop = $effect.root(() => {
    page = pageRange(() => token);
    $effect(() => void [page.query, page.zone, page.tz, page.today]);
  });
  flushSync();
  return page;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-25T23:30:00Z') });
  auth.set({
    user: { username: 'p', is_admin: false, timezone: 'Europe/Berlin' } as never, loading: false
  });
  range.set({ kind: 'custom', ...SEPTEMBER });
  sharedRange.set(null);
  sharedScope.set(null);
  clearHistory();
});
afterEach(() => {
  stop();
  selectedSpan.set(null);
  vi.useRealTimers();
});

describe('pageRange', () => {
  it('follows the range and the timezone of a signed-in user', () => {
    const page = open();
    expect(page.query).toEqual({
      params: { start: '2026-09-01', end: '2026-10-01' }, bucket: 'day', compare: true
    });
    expect([page.zone, page.tz, page.today]).toEqual(['Europe/Berlin', 'Europe/Berlin', '2026-12-26']);
    expect(page.ask()).toMatchObject({
      token: undefined, query: page.query, sel: { kind: 'custom', ...SEPTEMBER }, tz: 'Europe/Berlin'
    });

    range.set({ kind: 'custom', ...OCTOBER });
    expect(page.query.params).toEqual({ start: '2026-10-01', end: '2026-11-01' });
  });

  it('follows the narrowed range and the timezone of a share, whose dates need no conversion', () => {
    const page = open('tok');
    expect(page.query).toEqual({ params: undefined, bucket: 'day', compare: false });
    expect([page.zone, page.tz, page.today]).toEqual(['UTC', null, '2026-12-25']);

    sharedScope.set(AUCKLAND);
    sharedRange.set({ from: '2026-09-08', to: '2026-09-17' });
    expect(page.query.params).toEqual({ start: '2026-09-08', end: '2026-09-18' });
    expect([page.zone, page.tz, page.today]).toEqual(['Pacific/Auckland', null, '2026-12-26']);
    expect(page.ask()).toMatchObject({
      token: 'tok', sel: { kind: 'custom', from: '2026-09-08', to: '2026-09-17' },
      tz: 'Pacific/Auckland', scope: AUCKLAND
    });
  });

  it('takes the limits of a share from a scope that arrives after it asked', () => {
    const page = open('tok');
    const asked = page.ask();
    expect(page.limits(asked)).toEqual({ tz: 'UTC' });
    sharedScope.set(AUCKLAND);
    expect(page.limits(asked)).toEqual({ bounds: SEPTEMBER, tz: 'Pacific/Auckland' });
  });

  it('keeps the span of the loaded numbers while others load', () => {
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set(SEPTEMBER);
    const page = open('tok');
    const asked = page.ask();
    sharedRange.set(OCTOBER);
    selectedSpan.set({ span: OCTOBER, today: '2026-12-25' });
    expect(page.shownSpan(asked, true)).toEqual(SEPTEMBER);
    expect(page.shownSpan(asked, false)).toEqual(OCTOBER);
    expect(page.shownSpan(null, true)).toEqual(OCTOBER);
  });

  it('has no span before anything is selected', () => {
    expect(open().shownSpan(null, true)).toBeNull();
  });
});
