import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { mockApi } from '../test/mockApi';

let history: typeof import('./history').history;
let historyFrom: typeof import('./history').historyFrom;
let loadHistory: typeof import('./history').loadHistory;

const BOUNDS = { last: '2026-12-25' };
const point = (day: string, count: number) => ({ period: `${day}T00:00:00`, count });
const counts = () => {
  const h = get(history);
  return h.state === 'ready' ? h.counts : h.state;
};

function holdFetch() {
  const held: { url: string; respond: (body: unknown, status?: number) => void }[] = [];
  vi.stubGlobal('fetch', vi.fn((url: string) => new Promise<Response>((resolve) => {
    held.push({ url, respond: (body, status = 200) => resolve(new Response(JSON.stringify(body), { status })) });
  })));
  return held;
}

beforeEach(async () => {
  vi.resetModules();
  ({ history, historyFrom, loadHistory } = await import('./history'));
});
afterEach(() => vi.unstubAllGlobals());

describe('historyFrom', () => {
  it('fills days without listens with zero up to the last day', () => {
    const points = [point('2026-12-20', 3), point('2026-12-23', 5)];
    expect(historyFrom(points, BOUNDS)).toEqual({
      state: 'ready', span: { from: '2026-12-20', to: '2026-12-25' }, counts: [3, 0, 0, 5, 0, 0]
    });
  });
  it('starts at the given first day', () => {
    const got = historyFrom([point('2026-12-23', 5)], { first: '2026-12-21', last: '2026-12-25' });
    expect(got).toMatchObject({ span: { from: '2026-12-21', to: '2026-12-25' }, counts: [0, 0, 5, 0, 0] });
  });
  it('is empty without listens', () => {
    expect(historyFrom([], BOUNDS)).toEqual({ state: 'empty' });
  });
  it('is empty when every listen is after the last day', () => {
    expect(historyFrom([point('2026-12-26', 1)], BOUNDS)).toEqual({ state: 'empty' });
  });
  it('is empty when no listen lies between the given first and last day', () => {
    const bounds = { first: '2026-12-21', last: '2026-12-25' };
    expect(historyFrom([], bounds)).toEqual({ state: 'empty' });
    expect(historyFrom([point('2026-12-20', 1)], bounds)).toEqual({ state: 'empty' });
  });
});

describe('loadHistory', () => {
  it('asks for the whole daily history of the own account or of a share', async () => {
    const { calls } = mockApi({ '/stats/history': [], '/shared/t/history': [point('2026-12-25', 2)] });
    await loadHistory(undefined, BOUNDS);
    await loadHistory('t', BOUNDS);
    expect(calls).toEqual(['/stats/history?bucket=day', '/shared/t/history?bucket=day']);
    expect(counts()).toEqual([2]);
  });
  it('becomes unavailable when the request fails', async () => {
    mockApi({});
    await loadHistory(undefined, BOUNDS);
    expect(get(history)).toEqual({ state: 'unavailable' });
  });
  it('keeps the old series while the same history reloads', async () => {
    const held = holdFetch();
    const first = loadHistory(undefined, BOUNDS);
    expect(counts()).toBe('loading');
    held[0].respond([point('2026-12-25', 1)]);
    await first;
    const again = loadHistory(undefined, BOUNDS);
    expect(counts()).toEqual([1]);
    held[1].respond([point('2026-12-25', 2)]);
    await again;
    expect(counts()).toEqual([2]);
  });
  it('stays empty while an empty history reloads', async () => {
    mockApi({ '/stats/history': [] });
    await loadHistory(undefined, BOUNDS);
    const held = holdFetch();
    const again = loadHistory(undefined, BOUNDS);
    expect(counts()).toBe('empty');
    held[0].respond([point('2026-12-25', 1)]);
    await again;
    expect(counts()).toEqual([1]);
  });
  it('keeps the ready series when a reload fails', async () => {
    mockApi({ '/stats/history': [point('2026-12-25', 1)] });
    await loadHistory(undefined, BOUNDS);
    mockApi({});
    await loadHistory(undefined, BOUNDS);
    expect(counts()).toEqual([1]);
  });
  it('becomes unavailable when the history of another token fails', async () => {
    mockApi({ '/stats/history': [point('2026-12-25', 1)] });
    await loadHistory(undefined, BOUNDS);
    await loadHistory('t', BOUNDS);
    expect(counts()).toBe('unavailable');
  });
  it('drops the series of another token while loading', async () => {
    mockApi({ '/stats/history': [point('2026-12-25', 1)] });
    await loadHistory(undefined, BOUNDS);
    const held = holdFetch();
    const shared = loadHistory('t', BOUNDS);
    expect(counts()).toBe('loading');
    held[0].respond([point('2026-12-25', 7)]);
    await shared;
    expect(counts()).toEqual([7]);
  });
  it('lets a newer call win over an older one that resolves later', async () => {
    const held = holdFetch();
    const older = loadHistory(undefined, BOUNDS);
    const newer = loadHistory('t', BOUNDS);
    held[1].respond([point('2026-12-25', 2)]);
    await newer;
    held[0].respond([point('2026-12-25', 1)]);
    await older;
    expect(counts()).toEqual([2]);
  });
  it('lets a newer call win over an older one that fails later', async () => {
    const held = holdFetch();
    const older = loadHistory(undefined, BOUNDS);
    const newer = loadHistory('t', BOUNDS);
    held[1].respond([point('2026-12-25', 2)]);
    await newer;
    held[0].respond({ detail: 'boom' }, 500);
    await older;
    expect(counts()).toEqual([2]);
  });
});
