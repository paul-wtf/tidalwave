import { act, render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import TopPage from './TopPage.svelte';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { lastDays } from '#lib/days.ts';
import { auth } from '#lib/stores/auth.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import { selectedSpan } from '#lib/stores/shell.ts';

const NOW = new Date('2026-12-25T12:00:00Z');
const TODAY = '2026-12-25';
const SEPTEMBER = { kind: 'custom', from: '2026-09-01', to: '2026-09-30' } as const;
const OCTOBER = { kind: 'custom', from: '2026-10-01', to: '2026-10-31' } as const;
const KINDS = ['artists', 'tracks', 'albums'] as const;
type Kind = (typeof KINDS)[number];

const SUMMARY = {
  total_listens: 1284, distinct_artists: 95, distinct_tracks: 602, distinct_albums: 211,
  total_seconds: 291_600, unknown_duration_listens: 0
};
const NOTHING = Object.fromEntries(Object.keys(SUMMARY).map((key) => [key, 0]));
const RACE = {
  bucket: 'day', periods: ['2026-10-01T00:00:00', '2026-11-01T00:00:00'],
  artists: [{ artist: 'Daft Punk', image_url: null, totals: [5, 12] }]
};
const BODIES: Record<string, unknown> = {
  summary: SUMMARY,
  'metrics-over-time': [],
  clock: Array.from({ length: 24 }, (_, h) => (h === 20 ? 30 : 1)),
  'top-artists': [
    { artist: 'Daft Punk', count: 12, seconds: 5400, image_url: null },
    { artist: 'Kavinsky', count: 6, seconds: 2700, image_url: null }
  ],
  'top-tracks': [
    { track: 'Paradise', artist: 'Coldplay', count: 12, seconds: 5400, image_url: 'http://covers/paradise.png' },
    { track: 'Paradise', artist: 'George Ezra', count: 7, seconds: 2700, image_url: null }
  ],
  'top-albums': [{ album: 'Discovery', artist: 'Daft Punk', count: 12, seconds: 5400, image_url: null }],
  'artist-race': RACE
};
const EMPTY = { summary: NOTHING, clock: Array(24).fill(0), 'top-artists': [], 'top-tracks': [], 'top-albums': [] };

const last = (u: URL) => u.pathname.split('/').pop()!;
const settle = () => new Promise((r) => setTimeout(r, 50));
const button = (name: string) => screen.getByRole('button', { name });
const press = (name: string) => userEvent.click(button(name));
const vertices = (path: Element | null) => path?.getAttribute('d')?.match(/[ML]/g)?.length ?? 0;

function setup(kind: Kind, over: Record<string, unknown> = {}, token?: string) {
  const prefix = token ? `/shared/${token}` : '/stats';
  const api = mockApi(
    Object.fromEntries(Object.entries({ ...BODIES, ...over }).map(([path, body]) => [`${prefix}/${path}`, body]))
  );
  const view = render(TopPage, { props: { kind, token } });
  const one = (selector: string) => view.container.querySelector<HTMLElement>(selector);
  const rows = () => [...view.container.querySelectorAll('.page-body li')].map((row) => ({
    name: row.querySelector('.name')!.textContent,
    bar: row.querySelector<HTMLElement>('.fill')!.style.width,
    value: row.querySelector('.count')!.textContent
  }));
  return { ...view, ...api, one, rows };
}

async function show(kind: Kind, over: Record<string, unknown> = {}, token?: string) {
  const page = setup(kind, over, token);
  await screen.findByRole('heading', { level: 2, name: `Top ${kind}` });
  return page;
}

function loadHistoryOf(from: string) {
  const fetchPage = globalThis.fetch;
  const days = [from, TODAY].map((d) => ({ period: `${d}T00:00:00`, count: 3 }));
  vi.stubGlobal('fetch', vi.fn(async () => Response.json(days)));
  const loaded = loadHistory(undefined, { last: TODAY });
  vi.stubGlobal('fetch', fetchPage);
  return loaded;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: NOW });
  auth.set({ user: { username: 'p', is_admin: false, timezone: 'UTC' } as never, loading: false });
  range.set({ kind: 'rolling', key: '30d' });
  sharedRange.set(null);
  sharedScope.set(null);
  clearHistory();
});
afterEach(() => {
  selectedSpan.set(null);
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('the head of a list page', () => {
  it.each([
    ['artists', 'Artists', '95 artists in this range. Most played: Daft Punk.'],
    ['tracks', 'Tracks', '602 tracks in this range. Most played: Paradise — Coldplay.'],
    ['albums', 'Albums', '211 albums in this range. Most played: Discovery — Daft Punk.']
  ] as const)('opens with the section name and a summary: %s', async (kind, title, sentence) => {
    selectedSpan.set({ span: lastDays(30, TODAY), today: TODAY });
    const { one } = await show(kind);
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(new RegExp(`^${title}$`));
    expect(one('.sentence')).toHaveTextContent(sentence);
    expect(one('.eyebrow')).toHaveTextContent(`${kind} · nov 26 – dec 25`);
  });

  it('names the first album that has a name', async () => {
    const { one } = await show('albums', { 'top-albums': [
      { album: null, artist: 'Justice', count: 20, image_url: null },
      { album: 'Discovery', artist: 'Daft Punk', count: 12, image_url: null }
    ] });
    expect(one('.sentence')).toHaveTextContent(/Most played: Discovery — Daft Punk\.$/);
  });

  it('does not claim that nothing was played when no album has a name', async () => {
    const { one } = await show('albums', {
      summary: { ...SUMMARY, distinct_albums: 0 },
      'top-albums': [{ album: null, artist: 'Justice', count: 20, image_url: null }]
    });
    expect(one('.sentence')).toHaveTextContent(/^No album names in this range\.$/);
  });

  it('names what took the most time once the rows are sorted by it', async () => {
    const { release } = stubDeferredFetch((u) => BODIES[last(u)], (u) => u.searchParams.has('sort'));
    const { container } = render(TopPage, { props: { kind: 'artists' } });
    const sentence = () => container.querySelector('.sentence');
    await screen.findByRole('link', { name: 'Kavinsky' });
    await press('Time');
    await settle();
    expect(sentence()).toHaveTextContent(/Most played: Daft Punk\.$/);
    release();
    await waitFor(() => expect(sentence()).toHaveTextContent(/Most time: Daft Punk\.$/));
  });

  it('stands there before the first answer, and nothing says that the range is empty', async () => {
    const { release } = stubDeferredFetch((u) => ({ ...BODIES, ...EMPTY })[last(u)], () => true);
    render(TopPage, { props: { kind: 'artists' } });
    await settle();
    expect(screen.getByRole('heading', { level: 1, name: 'Artists' })).toBeInTheDocument();
    expect(button('Time')).toBeInTheDocument();
    expect(screen.queryByText('No data yet.')).toBeNull();
    expect(screen.queryByText('Nothing played in this range.')).toBeNull();
    release();
    expect(await screen.findByText('Nothing played in this range.')).toBeInTheDocument();
  });

  it.each(KINDS)('keeps its controls in the head: %s', async (kind) => {
    const { one } = await show(kind);
    const head = within(one('header')!);
    const names = (group: string) =>
      within(head.getByRole('group', { name: group })).getAllByRole('button').map((b) => b.textContent!.trim());
    expect(names('Sort by')).toEqual(['Listens', 'Time']);
    if (kind === 'artists') expect(names('View')).toEqual(['List', 'Race']);
    else expect(screen.queryByRole('group', { name: 'View' })).toBeNull();
    expect(head.queryAllByRole('button', { name: 'Collage' })).toHaveLength(kind === 'albums' ? 1 : 0);
  });

  it.each(KINDS)('draws all listens per bucket: %s', async (kind) => {
    const { container } = await show(kind, { 'metrics-over-time': [
      { period: '2026-12-01T00:00:00', listens: 7, artists: 2, albums: 3, seconds: 60 }
    ] });
    expect(vertices(container.querySelector('path.front'))).toBe(30);
    const values = within(screen.getByRole('list', { name: 'Values in the chart' }));
    expect(values.getByText(/^1 Dec 2026: 7 /)).toBeInTheDocument();
  });

  it('draws the hours of a single day', async () => {
    range.set({ kind: 'custom', from: '2026-12-01', to: '2026-12-01' });
    const { container } = await show('artists');
    expect(vertices(container.querySelector('path.front'))).toBe(24);
  });

  it('has no bucket switch', async () => {
    await show('artists');
    expect(screen.queryByLabelText('Bucket')).toBeNull();
    expect(screen.queryByRole('button', { name: /^(day|week|month)$/i })).toBeNull();
  });
});

describe('the list', () => {
  it.each(KINDS)('says so when nothing was played, only in the head: %s', async (kind) => {
    const { one } = setup(kind, EMPTY);
    await waitFor(() => expect(one('.sentence')).toHaveTextContent(/^Nothing played in this range\.$/));
    expect(one('.page-body')).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
  });

  it('is busy while a new sort or range loads, and a new sort leaves the head alone', async () => {
    const { release } = stubDeferredFetch(
      (u) => BODIES[last(u)],
      (u) => u.searchParams.has('sort') || u.searchParams.get('start') === '2026-10-01'
    );
    const { container } = render(TopPage, { props: { kind: 'artists' } });
    await screen.findByRole('link', { name: 'Kavinsky' });
    const busy = () => ['.page-body [aria-busy]', 'header']
      .map((part) => container.querySelector(part)!.getAttribute('aria-busy'));
    expect(busy()).toEqual(['false', 'false']);
    await press('Time');
    expect(busy()).toEqual(['true', 'false']);
    release();
    await waitFor(() => expect(busy()).toEqual(['false', 'false']));
    range.set(OCTOBER);
    await waitFor(() => expect(busy()).toEqual(['true', 'true']));
    release();
    await waitFor(() => expect(busy()).toEqual(['false', 'false']));
  });

  it('shows every item, with platform links and large covers', async () => {
    const { rows, one } = await show('artists', {
      'top-artists': Array.from({ length: 100 }, (_, i) => ({ artist: `Artist ${i}`, count: 200 - i, image_url: null }))
    });
    expect(rows()).toHaveLength(100);
    expect(screen.queryByRole('button', { name: /show/i })).toBeNull();
    expect(screen.getAllByRole('link', { name: /on Spotify/ })).toHaveLength(100);
    expect(one('.page-body li .placeholder')).toHaveStyle({ width: '44px' });
  });

  it('has covers for tracks', async () => {
    const { one } = await show('tracks');
    expect(one('.page-body li img')).toHaveAttribute('src', 'http://covers/paradise.png');
  });

  it('labels tracks with their artist so same-titled songs are distinguishable', async () => {
    await show('tracks');
    expect(screen.getByRole('link', { name: 'Paradise — Coldplay' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Paradise — George Ezra' })).toBeInTheDocument();
  });

  it('labels shared tracks with their artist as well', async () => {
    const { calls } = await show('tracks', {}, 'TOK');
    expect(screen.getByRole('link', { name: 'Paradise — Coldplay' }))
      .toHaveAttribute('href', '/s/TOK/track?artist=Coldplay&track=Paradise');
    expect(calls.every((c) => c.startsWith('/shared/TOK/'))).toBe(true);
  });
});

describe('sorting', () => {
  it('sorts by time with durations', async () => {
    const { calls, rows } = await show('artists');
    expect(rows()).toEqual([
      { name: 'Daft Punk', bar: '100%', value: '12' }, { name: 'Kavinsky', bar: '50%', value: '6' }
    ]);
    expect(button('Listens')).toHaveAttribute('aria-pressed', 'true');
    calls.length = 0;
    await press('Time');
    await screen.findByText('1h 30m');
    expect(button('Time')).toHaveAttribute('aria-pressed', 'true');
    expect(rows()).toEqual([
      { name: 'Daft Punk', bar: '100%', value: '1h 30m' }, { name: 'Kavinsky', bar: '50%', value: '45m' }
    ]);
    expect(calls).toEqual([expect.stringMatching(/^\/stats\/top-artists\?.*sort=time/)]);
  });

  it('keeps the old rows in their unit until the new ones arrive', async () => {
    const { release } = stubDeferredFetch((u) => BODIES[last(u)], (u) => u.searchParams.has('sort'));
    const { container } = render(TopPage, { props: { kind: 'artists' } });
    await screen.findByRole('link', { name: 'Kavinsky' });
    const values = () => [...container.querySelectorAll('.count')].map((c) => c.textContent);
    await press('Time');
    await settle();
    expect(button('Time')).toHaveAttribute('aria-pressed', 'true');
    expect(values()).toEqual(['12', '6']);
    release();
    await waitFor(() => expect(values()).toEqual(['1h 30m', '45m']));
  });

  it('ignores a slow answer for the sort before', async () => {
    const { release } = stubDeferredFetch((u) => BODIES[last(u)], (u) => u.searchParams.has('sort'));
    const { container } = render(TopPage, { props: { kind: 'artists' } });
    await screen.findByRole('link', { name: 'Kavinsky' });
    await press('Time');
    await press('Listens');
    release();
    await settle();
    expect(container.querySelector('.count')).toHaveTextContent(/^12$/);
    expect(button('Listens')).toHaveAttribute('aria-pressed', 'true');
  });

  it('honours a sort chosen before the first answer', async () => {
    const { release } = stubDeferredFetch((u) => BODIES[last(u)], (u) => !u.searchParams.has('sort'));
    render(TopPage, { props: { kind: 'artists' } });
    await press('Time');
    release();
    expect(await screen.findByText('1h 30m')).toBeInTheDocument();
  });

  it('keeps the sort in a new range', async () => {
    const { calls } = await show('artists');
    await press('Time');
    await screen.findByText('1h 30m');
    calls.length = 0;
    range.set(OCTOBER);
    await waitFor(() => expect(calls).toHaveLength(4));
    await settle();
    expect(calls.filter((c) => c.includes('top-artists'))).toEqual([expect.stringContaining('sort=time')]);
  });

  it('replaces the page with the error message when the new order cannot be loaded', async () => {
    stubDeferredFetch((u) => (u.searchParams.has('sort') ? undefined : BODIES[last(u)]), () => false);
    render(TopPage, { props: { kind: 'artists', token: 'TOK', errorMessage: 'Link revoked.' } });
    await screen.findByRole('link', { name: 'Kavinsky' });
    await press('Time');
    expect(await screen.findByText('Link revoked.')).toBeInTheDocument();
    expect(screen.queryByRole('heading')).toBeNull();
  });
});

describe('loading', () => {
  it('ignores a response that arrives after a newer request', async () => {
    const isSeptember = (u: URL) => u.searchParams.get('start') === '2026-09-01';
    range.set(SEPTEMBER);
    const { release } = stubDeferredFetch(
      (u) => last(u) === 'top-artists'
        ? [{ artist: isSeptember(u) ? 'Old' : 'New', count: 1, image_url: null }] : BODIES[last(u)],
      isSeptember
    );
    render(TopPage, { props: { kind: 'artists' } });
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(4));
    range.set(OCTOBER);
    await screen.findByRole('link', { name: 'New' });
    release();
    await settle();
    expect(screen.getByRole('link', { name: 'New' })).toBeInTheDocument();
    expect(screen.queryByText('Old')).toBeNull();
  });

  it('ignores the new order of the range before', async () => {
    const slow = (u: URL) => u.searchParams.has('sort') && u.searchParams.get('start') === '2026-09-01';
    range.set(SEPTEMBER);
    const { release } = stubDeferredFetch(
      (u) => last(u) === 'top-artists'
        ? [{ artist: slow(u) ? 'Old' : 'New', count: 1, seconds: 60, image_url: null }] : BODIES[last(u)],
      slow
    );
    render(TopPage, { props: { kind: 'artists' } });
    await screen.findByRole('link', { name: 'New' });
    await press('Time');
    const answering = globalThis.fetch;
    let open = () => {};
    const october = new Promise<void>((resolve) => (open = resolve));
    vi.stubGlobal('fetch', async (input: string) => {
      await october;
      return answering(input);
    });
    range.set(OCTOBER);
    await settle();
    release();
    await settle();
    expect(screen.getByRole('link', { name: 'New' })).toBeInTheDocument();
    open();
    expect(await screen.findByText('1m')).toBeInTheDocument();
    expect(screen.queryByText('Old')).toBeNull();
  });

  it('keeps list, ridge and eyebrow of the old range until the new one is there', async () => {
    range.set(SEPTEMBER);
    const { release } = stubDeferredFetch(
      (u) => BODIES[last(u)], (u) => u.searchParams.get('start') === '2026-10-01'
    );
    const { container } = render(TopPage, { props: { kind: 'artists' } });
    const one = (selector: string) => container.querySelector(selector);
    await screen.findByRole('link', { name: 'Kavinsky' });
    range.set(OCTOBER);
    await act(() => loadHistoryOf('2024-06-10'));
    await act(() => selectedSpan.set({ span: OCTOBER, today: TODAY }));
    expect(one('header')).toHaveAttribute('aria-busy', 'true');
    expect(screen.getByRole('link', { name: 'Kavinsky' })).toBeInTheDocument();
    expect(one('.eyebrow')).toHaveTextContent('artists · sep 1 – sep 30');
    expect(vertices(one('path.front'))).toBe(30);
    release();
    await waitFor(() => expect(one('header')).toHaveAttribute('aria-busy', 'false'));
    expect(one('.eyebrow')).toHaveTextContent('artists · oct 1 – oct 31');
    expect(vertices(one('path.front'))).toBe(31);
  });

  it.each([
    ['the clock moves on within the day', () => {
      vi.setSystemTime(new Date(NOW.getTime() + 5 * 60_000));
      refreshNow();
    }],
    ['the history arrives', () => loadHistoryOf('2024-06-10')],
    ['the selected span is published', () => selectedSpan.set({ span: lastDays(30, TODAY), today: TODAY })]
  ])('does not load again when %s', async (_, change) => {
    const { calls } = await show('artists');
    expect(calls).toHaveLength(4);
    await act(change);
    await settle();
    expect(calls).toHaveLength(4);
  });

  it('shows nothing of one share under another', async () => {
    const { release } = stubDeferredFetch(
      (u) => {
        const name = u.pathname.startsWith('/shared/one/') ? 'First' : 'Second';
        if (last(u) === 'top-artists') return [{ artist: name, count: 1, image_url: null }];
        if (last(u) === 'artist-race') return { ...RACE, artists: [{ artist: name, image_url: null, totals: [1, 2] }] };
        return BODIES[last(u)];
      },
      (u) => u.pathname.startsWith('/shared/two/')
    );
    const { container, rerender } = render(TopPage, { props: { kind: 'artists', token: 'one' } });
    await screen.findByRole('link', { name: 'First' });
    await rerender({ token: 'two' });
    await settle();
    expect(screen.queryByText('First')).toBeNull();
    expect(container.querySelector('path.front')).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
    release();
    expect(await screen.findByRole('link', { name: 'Second' })).toBeInTheDocument();

    await rerender({ token: 'one' });
    await press('Race');
    await screen.findByRole('slider');
    expect(screen.getByRole('link', { name: 'First' })).toBeInTheDocument();
    await rerender({ token: 'two' });
    await settle();
    expect(screen.queryByText('First')).toBeNull();
    release();
    expect(await screen.findByRole('link', { name: 'Second' })).toBeInTheDocument();
  });

  it('does not show the error of one share under another', async () => {
    stubDeferredFetch(
      (u) => (u.pathname.startsWith('/shared/two/') ? BODIES[last(u)] : undefined),
      (u) => u.pathname.startsWith('/shared/two/')
    );
    const { rerender } = render(TopPage, { props: { kind: 'artists', token: 'one' } });
    await screen.findByText('Could not load your stats. Please try again.');
    await rerender({ token: 'two' });
    expect(screen.queryByText('Could not load your stats. Please try again.')).toBeNull();
    expect(screen.getByRole('heading', { level: 1, name: 'Artists' })).toBeInTheDocument();
  });

  it('a shared view asks for the bucket of its range', async () => {
    const metrics = (calls: string[]) => calls.filter((c) => c.startsWith('/shared/TOK/metrics-over-time'));
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    const narrowed = await show('artists', {}, 'TOK');
    expect(metrics(narrowed.calls)).toEqual([expect.stringContaining('bucket=day')]);
    expect(narrowed.calls).toHaveLength(4);
    for (const call of narrowed.calls) expect(call).toContain('start=2026-11-01');
    narrowed.unmount();

    sharedRange.set(null);
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
    const { calls } = await show('artists', {}, 'TOK');
    expect(metrics(calls)).toEqual([expect.stringContaining('bucket=month')]);
  });

  it('asks only for the ridge again when a short history arrives', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { calls, one } = await show('albums');
    await act(() => loadHistoryOf('2026-01-01'));
    await settle();
    const asked = (path: string) => calls.filter((c) => c.startsWith(`/stats/${path}`));
    expect(asked('metrics-over-time')).toEqual([
      expect.stringContaining('bucket=month'), expect.stringContaining('bucket=week')
    ]);
    for (const path of ['summary', 'clock', 'top-albums']) expect(asked(path), path).toHaveLength(1);
    expect(one('.page-head')).toHaveAttribute('aria-busy', 'false');
  });

  it('replaces the page with the message of the page when it cannot be loaded, and recovers', async () => {
    mockApi({});
    render(TopPage, { props: { kind: 'albums', errorMessage: 'Not here.' } });
    expect(await screen.findByText('Not here.')).toBeInTheDocument();
    expect(screen.queryByRole('heading')).toBeNull();
    stubDeferredFetch((u) => BODIES[last(u)], () => false);
    range.set(OCTOBER);
    expect(await screen.findByRole('heading', { level: 1, name: 'Albums' })).toBeInTheDocument();
  });
});

describe('the collage', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  });

  it('opens from the albums page with the albums of the range', async () => {
    await show('albums');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await press('Collage');
    expect(screen.getByRole('dialog', { name: 'Cover collage' })).toBeInTheDocument();
    expect(screen.getByText('Only 1 album in this range.')).toBeInTheDocument();
  });

  it('is offered in a share view', async () => {
    const { calls } = await show('albums', {}, 'TOK');
    expect(button('Collage')).toBeEnabled();
    expect(calls.every((c) => c.startsWith('/shared/TOK/'))).toBe(true);
  });

  it('is disabled while the range has no albums', async () => {
    setup('albums', EMPTY);
    await screen.findByText('Nothing played in this range.');
    expect(button('Collage')).toBeDisabled();
  });

  it('is disabled while no album has a name', async () => {
    await show('albums', { 'top-albums': [{ album: null, artist: 'Justice', count: 20, image_url: null }] });
    expect(button('Collage')).toBeDisabled();
  });
});

describe('the race', () => {
  it('is not there when nothing was played', async () => {
    const { one } = setup('artists', { ...EMPTY, 'artist-race': { bucket: 'day', periods: [], artists: [] } });
    await screen.findByText('Nothing played in this range.');
    await press('Race');
    await settle();
    expect(button('Race')).toHaveAttribute('aria-pressed', 'true');
    expect(one('.page-body')).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
  });

  it('stands in place of the list', async () => {
    const { calls, one } = await show('artists');
    expect(button('List')).toHaveAttribute('aria-pressed', 'true');
    expect(calls.some((c) => c.includes('artist-race'))).toBe(false);

    await press('Race');
    await screen.findByRole('slider', { name: 'Position in the race' });
    expect(button('Race')).toHaveAttribute('aria-pressed', 'true');
    expect(screen.queryByRole('heading', { name: 'Top artists' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Kavinsky' })).toBeNull();
    expect(screen.getByRole('heading', { level: 1, name: 'Artists' })).toBeInTheDocument();
    expect(one('.sentence')).toHaveTextContent(/^95 artists/);
    expect(calls.filter((c) => c.includes('artist-race'))).toHaveLength(1);

    await press('List');
    expect(screen.getByRole('heading', { name: 'Top artists' })).toBeInTheDocument();
  });

  it('is offered in a share view', async () => {
    const { calls } = await show('artists', {}, 'TOK');
    await press('Race');
    await screen.findByRole('slider');
    expect(calls.every((c) => c.startsWith('/shared/TOK/'))).toBe(true);
  });
});
