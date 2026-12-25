import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';
import { auth } from './auth';
import { clearHistory, history } from './history';
import { now } from './now';
import { sharedRange, sharedScope } from './sharedRange';
import { loadViewHistory } from './viewHistory';

const point = (day: string, count = 1) => ({ period: `${day}T00:00:00`, count });
const NOVEMBER = { floor: '2026-10-31T23:00:00Z', ceiling: '2026-11-30T23:00:00Z', tz: 'Europe/Berlin' };

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-25T23:30:00Z') });
  auth.set({ user: { username: 'paul', timezone: 'Europe/Berlin' } as never, loading: false });
  sharedRange.set(null);
  sharedScope.set(null);
  clearHistory();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('loadViewHistory', () => {
  it('ends the own history today in the timezone of the user', async () => {
    mockApi({ '/stats/history': [point('2026-12-24')] });
    await loadViewHistory();
    expect(get(history)).toMatchObject({ span: { from: '2026-12-24', to: '2026-12-26' } });
  });

  it('bounds the history of a share by its scope and publishes both', async () => {
    mockApi({ '/shared/tok/scope': NOVEMBER, '/shared/tok/history': [point('2026-11-10')] });
    await loadViewHistory('tok');
    const span = { from: '2026-11-01', to: '2026-11-30' };
    expect(get(history)).toMatchObject({ state: 'ready', span });
    expect(get(sharedScope)).toEqual({ span, tz: 'Europe/Berlin' });
  });

  it('takes the first listen as the start of a share without a floor', async () => {
    mockApi({
      '/shared/tok/scope': { floor: null, ceiling: null, tz: 'UTC' },
      '/shared/tok/history': [point('2026-11-10')]
    });
    await loadViewHistory('tok');
    expect(get(sharedScope)).toEqual({ span: { from: '2026-11-10', to: '2026-12-25' }, tz: 'UTC' });
  });

  it('keeps the scope when only the history fails', async () => {
    mockApi({ '/shared/tok/scope': NOVEMBER });
    await loadViewHistory('tok');
    expect(get(history)).toEqual({ state: 'unavailable' });
    expect(get(sharedScope)).toEqual({
      span: { from: '2026-11-01', to: '2026-11-30' }, tz: 'Europe/Berlin'
    });
  });

  describe('on the next day of a share', () => {
    const scope = (floor: string | null) => ({ floor, ceiling: null, tz: 'UTC' });

    async function nextDay(before: string | null, after: string | null) {
      mockApi({ '/shared/tok/scope': scope(before), '/shared/tok/history': [point('2026-12-20')] });
      await loadViewHistory('tok');
      sharedRange.set({ from: '2026-12-19', to: '2026-12-21' });
      vi.setSystemTime(new Date('2026-12-26T00:05:00Z'));
      const stop = now.subscribe(() => {});
      mockApi({ '/shared/tok/scope': scope(after) });
      await loadViewHistory('tok');
      stop();
    }

    it('moves the scope and the narrowed range on, also when the history fails', async () => {
      await nextDay('2026-12-19T00:00:00Z', '2026-12-20T00:00:00Z');
      expect(get(sharedScope)?.span).toEqual({ from: '2026-12-20', to: '2026-12-26' });
      expect(get(sharedRange)).toEqual({ from: '2026-12-20', to: '2026-12-21' });
    });

    it('takes only the start from the series when the share has no first day', async () => {
      await nextDay(null, null);
      expect(get(sharedScope)?.span).toEqual({ from: '2026-12-20', to: '2026-12-26' });
    });
  });

  it('a revoked share ends in unavailable', async () => {
    mockApi({});
    await loadViewHistory('gone');
    expect(get(history)).toEqual({ state: 'unavailable' });
    expect(get(sharedScope)).toBeNull();
  });

  describe('when the scope fails and the history would answer', () => {
    const scopeFails = () =>
      stubFetch((_, url) =>
        url.endsWith('/scope')
          ? new Response(null, { status: 503 })
          : Response.json([point('2026-11-20', 5)])
      );

    it('guesses no scope on the first load', async () => {
      const seen = scopeFails();
      await loadViewHistory('tok');
      expect(get(history)).toEqual({ state: 'unavailable' });
      expect(get(sharedScope)).toBeNull();
      expect(seen).toEqual(['GET /shared/tok/scope']);
    });

    it('keeps the series and the scope on a reload', async () => {
      mockApi({ '/shared/tok/scope': NOVEMBER, '/shared/tok/history': [point('2026-11-10')] });
      await loadViewHistory('tok');
      const before = [get(history), get(sharedScope)];
      scopeFails();
      await loadViewHistory('tok');
      expect([get(history), get(sharedScope)]).toEqual(before);
    });

    it('does not keep the series of another view', async () => {
      mockApi({ '/stats/history': [point('2026-12-24')] });
      await loadViewHistory();
      scopeFails();
      await loadViewHistory('tok');
      expect(get(history)).toEqual({ state: 'unavailable' });
    });
  });

  it('forgets a share whose scope arrives after the view has changed', async () => {
    const { release } = stubDeferredFetch(
      (url) => (url.pathname.endsWith('/scope') ? NOVEMBER : [point('2026-12-24', url.pathname === '/stats/history' ? 1 : 9)]),
      (url) => url.pathname.endsWith('/scope')
    );
    const shared = loadViewHistory('tok');
    await loadViewHistory();
    release();
    await shared;
    expect(get(history)).toMatchObject({ counts: [1, 0, 0] });
    expect(get(sharedScope)).toBeNull();
  });
});

describe('clearHistory', () => {
  it('drops the series and a load that is still on its way', async () => {
    const { release } = stubDeferredFetch(() => [point('2026-12-24')], () => true);
    const old = loadViewHistory();
    clearHistory();
    release();
    await old;
    expect(get(history)).toEqual({ state: 'loading' });
  });
});
