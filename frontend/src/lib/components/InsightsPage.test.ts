import { act, render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import type { Span } from '#lib/days.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { auth } from '#lib/stores/auth.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { selectedSpan } from '#lib/stores/shell.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import InsightsPage from './InsightsPage.svelte';

const NOW = new Date('2026-12-25T12:00:00Z');
const TODAY = '2026-12-25';
const NOVEMBER = { kind: 'custom', from: '2026-11-01', to: '2026-11-30' } as const;
const OCTOBER = { kind: 'custom', from: '2026-10-01', to: '2026-10-31' } as const;
const HOURS = Array.from({ length: 24 }, (_, h) => (h === 20 ? 30 : 1));
const NO_RECORDS = {
  longest_streak: null, current_streak: null, busiest_day: null, longest_session: null
};
const RECORDS = {
  longest_streak: { days: 41, start: '2026-03-02', end: '2026-04-11' },
  current_streak: { days: 12, start: '2026-12-14' },
  busiest_day: { date: '2026-10-05', listens: 8 },
  longest_session: { start: '2026-10-05T18:00:00Z', listens: 6, seconds: 3600 }
};

const song = (i: number) => (
  { track: `Song ${i}`, artist: 'Justice', first_listen: '2026-12-02T12:00:00Z', listens: 1 }
);

const BODIES: Record<string, unknown> = {
  'on-this-day': [
    { year: 2024, listens: 5, top_tracks: [{ track: 'Vienna', artist: 'Billy Joel', count: 5 }] },
    { year: 2025, listens: 3, top_tracks: [{ track: 'Aerodynamic', artist: 'Daft Punk', count: 3 }] }
  ],
  records: RECORDS,
  heatmap: {
    start: '2025-12-26', end: TODAY,
    days: [{ date: '2026-11-25', listens: 2 }, { date: '2026-11-26', listens: 2 }]
  },
  milestones: {
    total: 1200,
    reached: [{ count: 1000, played_at: '2026-01-05T10:00:00+00:00', track: 'Nightcall', artist: 'Kavinsky', album: null }],
    next: { count: 5000, remaining: 3800 }
  },
  'hour-weekday': Array.from({ length: 7 }, () => new Array(24).fill(1)),
  genres: (u: URL) => ({
    genres: [{ genre: 'synthwave', listens: 40, seconds: u.searchParams.has('sort') ? 7200 : undefined, artists: 3 }],
    artists: 3, tagged_artists: 3
  }),
  decades: { decades: [{ decade: 2010, listens: 40 }], known: 40, unknown: 0, pending: 0 },
  'album-runs': {
    total: 1,
    runs: [{
      artist: 'Daft Punk', album: 'Discovery', started_at: '2026-12-10T20:15:00Z', tracks: 14,
      listens: 14, seconds: 3660, image_url: null
    }]
  },
  'taste-evolution': (u: URL) => ({
    bucket: u.searchParams.get('bucket'),
    genres: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: 'synthwave', values: [10, 20] }] },
    decades: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: '2010s', values: [10, 20] }] }
  }),
  habits: {
    session_count: 4,
    avg_session_minutes: 28.5,
    avg_session_tracks: 7.2,
    top_openers: [{ track: 'Nightcall', artist: 'Kavinsky', count: 3 }],
    repeat_streaks: [{ track: 'Nightcall', artist: 'Kavinsky', count: 4, started_at: '2026-10-05T10:00:00Z' }],
    monthly_discovery: [{ month: '2026-10', new_listens: 5, total_listens: 20, rate: 0.25 }]
  },
  discoveries: {
    new_artists: [], new_tracks_count: 8, new_tracks: Array.from({ length: 8 }, (_, i) => song(i + 1)),
    rediscoveries: []
  },
  'metrics-over-time': [{ period: '2026-12-20T00:00:00', listens: 9, artists: 1, albums: 1, seconds: 60 }],
  clock: HOURS
};
const EMPTY: Record<string, unknown> = {
  'on-this-day': [],
  records: NO_RECORDS,
  heatmap: { start: '2025-12-26', end: TODAY, days: [] },
  milestones: { total: 0, reached: [], next: null },
  'hour-weekday': Array.from({ length: 7 }, () => new Array(24).fill(0)),
  genres: { genres: [], artists: 0, tagged_artists: 0 },
  decades: { decades: [], known: 0, unknown: 0, pending: 0 },
  'album-runs': { total: 0, runs: [] },
  'taste-evolution': {
    bucket: 'month', genres: { periods: [], series: [] }, decades: { periods: [], series: [] }
  },
  habits: {
    session_count: 0, avg_session_minutes: 0, avg_session_tracks: 0, top_openers: [],
    repeat_streaks: [], monthly_discovery: []
  },
  discoveries: { new_artists: [], new_tracks_count: 0, new_tracks: [], rediscoveries: [] },
  'metrics-over-time': [],
  clock: new Array(24).fill(0)
};

const settle = () => act(() => new Promise((r) => setTimeout(r, 30)));
const pathOf = (u: URL) => u.pathname.split('/').at(-1)!;
const isRidge = (u: URL) => ['metrics-over-time', 'clock'].includes(pathOf(u));

/** Every request of the page is answered; a function answers by the query. */
function serve(over: Record<string, unknown> = {}, slow: (u: URL) => boolean = () => false) {
  const { release } = stubDeferredFetch((u) => {
    const body = { ...BODIES, ...over }[pathOf(u)];
    return typeof body === 'function' ? body(u) : body;
  }, slow);
  const calls = () => vi.mocked(fetch).mock.calls.map(([url]) => new URL(String(url), 'http://localhost'));
  return {
    release: () => act(release),
    /** All but the two requests of the ridge. */
    page: () => calls().filter((u) => !isRidge(u)),
    calls: (path: string) => calls().filter((u) => pathOf(u) === path)
  };
}

async function show(over: Record<string, unknown> = {}, token?: string) {
  const api = serve(over);
  const view = render(InsightsPage, { props: { token } });
  await waitFor(() =>
    expect(view.container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false'));
  return { ...view, ...api, one: (selector: string) => view.container.querySelector(selector) };
}

function history(span: Span) {
  const fetchPage = globalThis.fetch;
  const days = [span.from, span.to].map((d) => ({ period: `${d}T00:00:00`, count: 3 }));
  vi.stubGlobal('fetch', vi.fn(async () => Response.json(days)));
  const loaded = loadHistory(undefined, { last: span.to });
  vi.stubGlobal('fetch', fetchPage);
  return act(() => loaded);
}

const h1 = () => screen.getByRole('heading', { level: 1 });
const chapter = (name: string) => screen.getByRole('region', { name });
const start = (u: URL) => u.searchParams.get('start');
const bounds = (urls: URL[]) => urls.map((u) => [start(u), u.searchParams.get('end')]);
const vertices = (path: Element | null) => path?.getAttribute('d')?.match(/[ML]/g)?.length ?? 0;
const cell = (day: string) => document.querySelector(`a[href="/history?date=${day}"] rect`);
const me = (timezone: string) => ({
  user: { username: 'p', is_admin: false, timezone, tidal_user_id: '1' }, loading: false
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: NOW });
  auth.set(me('UTC'));
  range.set({ kind: 'rolling', key: '30d' });
  sharedRange.set(null);
  sharedScope.set(null);
  clearHistory();
});
afterEach(() => {
  selectedSpan.set(null);
  location.hash = '';
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('InsightsPage, head', () => {
  it('opens with the current streak', async () => {
    const { one } = await show();
    expect(h1()).toHaveTextContent('12 days in a row');
    expect(one('.sentence')).toHaveTextContent('Longest streak 41 days, Mar 2 – Apr 11. Busiest day Oct 5');
    expect(one('.meta')).toHaveTextContent('3,800 listens to 5,000 · longest session Oct 5');
    expect(one('.page-head')).toHaveStyle({ height: '350px' });
    expect(one('.page-head')).toHaveAttribute('data-size', 'small');
  });

  it('stands from the first paint and says nothing about numbers it does not have', async () => {
    const { release } = serve({}, () => true);
    const { container } = render(InsightsPage);
    await settle();
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(h1().textContent).toContain('\u00a0');
    expect(container).not.toHaveTextContent(/in a row|Nothing played|Insights/);
    expect(screen.queryByRole('region')).toBeNull();
    await release();
    await waitFor(() => expect(h1()).toHaveTextContent('12 days in a row'));
  });

  it('draws the listens of each day and lists their values', async () => {
    const { one } = await show();
    expect(vertices(one('path.front'))).toBe(30);
    const rows = within(screen.getByRole('list', { name: 'Values in the chart' })).getAllByRole('listitem');
    expect(rows).toHaveLength(30);
    expect(rows[24]).toHaveTextContent('20 Dec 2026: 9 songs');
  });

  it('draws the hours where the range has too few days', async () => {
    range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-20' });
    const { one } = await show();
    expect(vertices(one('path.front'))).toBe(24);
    const rows = within(screen.getByRole('list', { name: 'Values in the chart' })).getAllByRole('listitem');
    expect(rows[20]).toHaveTextContent('8 pm: 30 songs');
  });

  it.each(['metrics-over-time', 'clock'])('has no ridge when %s fails', async (path) => {
    const { one } = await show({ [path]: undefined });
    expect(h1()).toHaveTextContent('12 days in a row');
    expect(one('path.front')).toBeNull();
    expect(chapter('Time')).toBeInTheDocument();
  });

  it('links on this day in the head to the list', async () => {
    await show();
    const link = screen.getByRole('link', { name: /on this day/ });
    expect(link).toHaveAttribute('href', '#on-this-day');
    expect(link).toHaveTextContent('on this day · 2025');
    expect(link).toHaveTextContent('3 listens');
    expect(link).toHaveTextContent('Aerodynamic');
    expect(link).toHaveTextContent('Daft Punk');
    expect(chapter('Time').querySelector('#on-this-day')).not.toBeNull();
  });

  it('hides on this day when there is none', async () => {
    const { one } = await show({ 'on-this-day': [] });
    expect(one('.page-head')).not.toHaveTextContent(/on this day/);
    expect(document.querySelector('#on-this-day')).toBeNull();
  });

  it('lists a year without listens, but not in the head', async () => {
    const { one } = await show({ 'on-this-day': [{ year: 2025, listens: 0, top_tracks: [] }] });
    expect(one('.page-head')).not.toHaveTextContent(/on this day/);
    expect(document.querySelector('#on-this-day')).toHaveTextContent('2025');
  });

  it('gives the days in the timezone of the view', async () => {
    vi.setSystemTime(new Date('2026-12-31T23:30:00Z'));
    auth.set(me('Europe/Berlin'));
    range.set({ kind: 'rolling', key: '30d' });
    const { one } = await show();
    expect(one('.sentence')).toHaveTextContent('Busiest day Oct 5, 2026');
  });
});

describe('InsightsPage, body', () => {
  const headings = () =>
    Array.from(document.querySelectorAll('h2, h3')).map((h) => `${h.tagName} ${h.textContent}`);

  it('groups the blocks into three chapters', async () => {
    await show();
    expect(headings()).toEqual([
      'H2 Time', 'H3 Listening heatmap', 'H3 By weekday and hour (UTC)', 'H3 Sessions', 'H3 On this day',
      'H2 Taste', 'H3 Genres', 'H3 By decade', 'H3 Taste over time', 'H3 Discoveries',
      'H2 Marks', 'H3 Milestones', 'H3 Albums played through'
    ]);
    for (const [name, id] of [['Time', 'time'], ['Taste', 'taste'], ['Marks', 'marks']]) {
      expect(chapter(name)).toHaveAttribute('id', id);
    }
    expect(within(chapter('Time')).getByRole('group', { name: 'Heatmap days' })).toBeInTheDocument();
    expect(within(chapter('Taste')).getByRole('link', { name: 'synthwave' })).toBeInTheDocument();
    expect(within(chapter('Taste')).getByRole('img', { name: 'Listens by release decade' })).toBeInTheDocument();
    expect(within(chapter('Taste')).getByRole('img', { name: 'Share of listens from new artists per month' }))
      .toBeInTheDocument();
    expect(within(chapter('Marks')).getByRole('progressbar')).toBeInTheDocument();
    expect(document.querySelector('.glass')).toBeNull();
  });

  it('renders for a range without listens', async () => {
    const { one } = await show(EMPTY);
    expect(h1().textContent).toBe('Insights');
    expect(one('.sentence')).toHaveTextContent(/^Nothing played in this range\.$/);
    for (const name of ['Time', 'Taste', 'Marks']) expect(chapter(name)).toBeInTheDocument();
  });

  it('keeps the hint for all time', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { calls } = await show();
    expect(screen.getByText('Pick a range to see discoveries.')).toBeInTheDocument();
    expect(calls('discoveries')).toHaveLength(0);
  });

  it('keeps the hint with the numbers of all time until those of a range are there', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { release } = serve({}, (u) => start(u) === OCTOBER.from);
    render(InsightsPage);
    const hint = await screen.findByText('Pick a range to see discoveries.');
    const block = hint.closest('section');
    range.set(OCTOBER);
    await settle();
    expect(hint).toBeInTheDocument();
    await release();
    expect(await screen.findByText('New tracks (8)')).toBeInTheDocument();
    expect(hint).not.toBeInTheDocument();
    expect(block).toBeInTheDocument();
  });

  it('shows an error message when a request fails', async () => {
    serve({ habits: undefined });
    render(InsightsPage);
    expect(await screen.findByText('Could not load this page. Please try again.')).toBeInTheDocument();
    expect(screen.queryByRole('region')).toBeNull();
  });
});

describe('InsightsPage, heatmap', () => {
  it('asks for the heatmap year that ends with the selection', async () => {
    const { calls } = await show();
    expect(bounds(calls('heatmap'))).toEqual([['2025-12-26', '2026-12-26']]);
    expect(cell('2026-11-25')).toHaveClass('out');
    expect(cell('2026-11-26')).not.toHaveClass('out');
  });

  it('asks for the heatmap of the new range when it changes', async () => {
    const { calls } = await show();
    await act(() => range.set(OCTOBER));
    await waitFor(() => expect(calls('heatmap')).toHaveLength(2));
    expect(bounds(calls('heatmap'))[1]).toEqual(['2025-11-01', '2026-11-01']);
    await waitFor(() => expect(cell('2026-11-26')).toHaveClass('out'));
  });

  it('ends today for a range that ends in the future', async () => {
    range.set({ kind: 'custom', from: '2026-12-01', to: '2026-12-31' });
    const { calls } = await show();
    expect(bounds(calls('heatmap'))).toEqual([['2025-12-26', '2026-12-26']]);
  });

  it('asks without bounds over all time, and fits the selection when the history arrives', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { calls } = await show();
    expect(bounds(calls('heatmap'))).toEqual([[null, null]]);
    expect(cell('2026-11-25')).not.toHaveClass('out');
    await history({ from: '2026-11-26', to: TODAY });
    expect(cell('2026-11-25')).toHaveClass('out');
    expect(calls('heatmap')).toHaveLength(1);
  });

  it('says nothing about bright cells when the selection covers all of them', async () => {
    sharedScope.set({ span: { from: '2026-11-26', to: TODAY }, tz: 'UTC' });
    await show({ heatmap: { start: '2026-11-26', end: TODAY, days: [] } }, 'tok');
    expect(screen.queryByText(/bright cells/)).toBeNull();
  });
});

describe('InsightsPage, loading', () => {
  it('sends the selected range to range-bound endpoints but not to on-this-day or milestones', async () => {
    const { page, calls } = await show();
    expect(page()).toHaveLength(11);
    for (const path of ['on-this-day', 'milestones']) expect(calls(path).map((u) => u.search)).toEqual(['']);
    for (const path of [
      'records', 'hour-weekday', 'discoveries', 'genres', 'decades', 'album-runs', 'taste-evolution',
      'habits', 'metrics-over-time', 'clock'
    ]) {
      expect(calls(path).map(start), path).toEqual(['2026-11-26']);
    }
  });

  it('asks nothing new over all time when the history arrives and moves the bucket', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { page, calls } = await show();
    expect(page()).toHaveLength(10);
    expect(calls('metrics-over-time').map((u) => u.searchParams.get('bucket'))).toEqual(['month']);
    await history({ from: '2026-11-01', to: TODAY });
    await settle();
    expect(page()).toHaveLength(10);
    expect(calls('metrics-over-time').map((u) => u.searchParams.get('bucket'))).toEqual(['month', 'day']);
  });

  it.each([
    ['the clock moves on within the day', () => {
      vi.setSystemTime(new Date(NOW.getTime() + 5 * 60_000));
      refreshNow();
    }],
    ['a history arrives that leaves the bucket', () => history({ from: '2024-06-10', to: TODAY })],
    ['the same range is picked again', () => range.set({ kind: 'rolling', key: '30d' })],
    ['the selected span is published', () =>
      selectedSpan.set({ span: { from: '2026-11-26', to: TODAY }, today: TODAY })]
  ])('asks nothing new when %s', async (_, change) => {
    const { page, calls } = await show();
    await act(change);
    await settle();
    expect(page()).toHaveLength(11);
    expect(calls('metrics-over-time')).toHaveLength(1);
  });

  it('is not loading once the ridge has followed the bucket of the history', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { release, page } = serve({}, (u) => u.searchParams.get('bucket') === 'day');
    const { container } = render(InsightsPage);
    const head = () => container.querySelector('.page-head');
    await waitFor(() => expect(head()).toHaveAttribute('aria-busy', 'false'));
    await history({ from: '2026-11-01', to: TODAY });
    expect(head()).toHaveAttribute('aria-busy', 'true');
    await release();
    await waitFor(() => expect(head()).toHaveAttribute('aria-busy', 'false'));
    expect(container.querySelector('.ridge')).not.toHaveClass('loading');
    expect(vertices(container.querySelector('path.front'))).toBe(55);
    expect(page()).toHaveLength(10);
  });

  it('drops the ridge of an earlier bucket that arrives last', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { release, calls } = serve({}, (u) => u.searchParams.get('bucket') === 'month' && isRidge(u));
    const { container } = render(InsightsPage);
    await waitFor(() => expect(calls('metrics-over-time')).toHaveLength(1));
    await history({ from: '2026-11-01', to: TODAY });
    const ridge = () => vertices(container.querySelector('path.front'));
    await waitFor(() => expect(ridge()).toBe(55));
    await release();
    await settle();
    expect(ridge()).toBe(55);
  });

  it('asks again over all time after a timezone change', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { page } = await show();
    expect(page()).toHaveLength(10);
    auth.set(me('Europe/Berlin'));
    await waitFor(() => expect(page()).toHaveLength(20));
  });

  it('keeps the old numbers and the dimmed old ridge until the new data is there', async () => {
    range.set(NOVEMBER);
    const publish = (span: Span) => act(() => selectedSpan.set({ span, today: TODAY }));
    await publish(NOVEMBER);
    await history({ from: '2024-06-10', to: TODAY });
    const { release } = serve({
      records: (u: URL) => (start(u) === OCTOBER.from
        ? { ...RECORDS, current_streak: { days: 5, start: '2026-10-27' } } : RECORDS)
    }, (u) => start(u) === OCTOBER.from && !isRidge(u));
    const { container } = render(InsightsPage);
    await screen.findByRole('region', { name: 'Time' });
    const one = (selector: string) => container.querySelector(selector);
    expect(one('.eyebrow')).toHaveTextContent('insights · nov 1 – nov 30');
    expect(vertices(one('path.front'))).toBe(30);

    range.set(OCTOBER);
    await publish(OCTOBER);
    await settle();
    expect(one('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(one('.ridge')).toHaveClass('loading');
    expect(vertices(one('path.front'))).toBe(30);
    expect(h1()).toHaveTextContent('12 days');
    expect(one('.eyebrow')).toHaveTextContent('insights · nov 1 – nov 30');

    await release();
    await waitFor(() => expect(one('.page-head')).toHaveAttribute('aria-busy', 'false'));
    expect(vertices(one('path.front'))).toBe(31);
    expect(h1()).toHaveTextContent('5 days');
    expect(one('.eyebrow')).toHaveTextContent('insights · oct 1 – oct 31');
  });

  it('ignores a response that arrives after a newer request', async () => {
    range.set(NOVEMBER);
    const { release, page } = serve({
      records: (u: URL) => (start(u) === NOVEMBER.from
        ? { ...RECORDS, current_streak: { days: 99, start: '2026-09-18' } } : RECORDS)
    }, (u) => start(u) === NOVEMBER.from);
    render(InsightsPage);
    await waitFor(() => expect(page()).toHaveLength(11));
    range.set(OCTOBER);
    await waitFor(() => expect(h1()).toHaveTextContent('12 days'));
    await release();
    await settle();
    expect(h1()).toHaveTextContent('12 days');
  });

  it('shows a good range after a failed one', async () => {
    serve({ habits: (u: URL) => (start(u) === OCTOBER.from ? undefined : BODIES.habits) });
    render(InsightsPage);
    await screen.findByRole('region', { name: 'Time' });
    range.set(OCTOBER);
    await screen.findByText(/^Could not load/);
    range.set(NOVEMBER);
    expect(await screen.findByRole('region', { name: 'Time' })).toBeInTheDocument();
    expect(screen.queryByText(/^Could not load/)).toBeNull();
  });
});

describe('InsightsPage, switches', () => {
  const button = (name: string) => screen.getByRole('button', { name });

  it('the sort switch asks only for the genres and keeps the opened list', async () => {
    const { page, calls, one } = await show();
    await userEvent.click(button('show all (8)'));
    await userEvent.click(button('Time'));
    await waitFor(() => expect(screen.getByText('2h 0m')).toBeInTheDocument());
    expect(button('Time')).toHaveAttribute('aria-pressed', 'true');
    expect(page()).toHaveLength(12);
    expect(calls('genres').map((u) => u.search)).toEqual([
      '?limit=10&start=2026-11-26', '?limit=10&start=2026-11-26&sort=time'
    ]);
    expect(button('show less')).toBeInTheDocument();
    expect(one('.page-head')).toHaveAttribute('aria-busy', 'false');
  });

  it('the switch on taste over time asks only for that chart', async () => {
    const { page, calls } = await show();
    await userEvent.click(button('Yearly'));
    await waitFor(() => expect(button('Yearly')).toHaveAttribute('aria-pressed', 'true'));
    expect(page()).toHaveLength(12);
    expect(calls('taste-evolution').map((u) => u.searchParams.get('bucket'))).toEqual(['month', 'year']);
  });

  it('a range change asks for everything with the positions of the switches', async () => {
    const { page, calls } = await show();
    await userEvent.click(button('Time'));
    await userEvent.click(button('Yearly'));
    await waitFor(() => expect(button('Yearly')).toHaveAttribute('aria-pressed', 'true'));
    range.set(OCTOBER);
    await waitFor(() => expect(page()).toHaveLength(11 + 2 + 11));
    await settle();
    expect(page()).toHaveLength(24);
    expect(calls('genres')[2].search).toBe('?limit=10&start=2026-10-01&end=2026-11-01&sort=time');
    expect(calls('taste-evolution')[2].searchParams.get('bucket')).toBe('year');
    expect(button('Time')).toHaveAttribute('aria-pressed', 'true');
  });

  it('keeps data and position when the request of a switch fails', async () => {
    const { calls } = await show({
      genres: (u: URL) => (u.searchParams.has('sort') ? undefined : (BODIES.genres as (u: URL) => unknown)(u))
    });
    await userEvent.click(button('Time'));
    await settle();
    expect(button('Listens')).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('link', { name: 'synthwave' })).toBeInTheDocument();
    expect(screen.queryByText(/^Could not load/)).toBeNull();
    range.set(OCTOBER);
    await waitFor(() => expect(calls('genres')).toHaveLength(3));
    expect(calls('genres')[2].searchParams.has('sort')).toBe(false);
  });

  it('drops the answer of a switch that the range has overtaken', async () => {
    const { release, calls } = serve({
      genres: (u: URL) => ({
        genres: [{ genre: start(u) === OCTOBER.from ? 'october' : 'before', listens: 4, seconds: 60, artists: 1 }],
        artists: 1, tagged_artists: 1
      })
    }, (u) => u.searchParams.has('sort') && start(u) !== OCTOBER.from);
    render(InsightsPage);
    await screen.findByRole('link', { name: 'before' });
    await userEvent.click(button('Time'));
    range.set(OCTOBER);
    await screen.findByRole('link', { name: 'october' });
    await release();
    await settle();
    expect(screen.getByRole('link', { name: 'october' })).toBeInTheDocument();
    expect(button('Time')).toHaveAttribute('aria-pressed', 'true');
    expect(calls('genres')).toHaveLength(3);
  });

  it('holds a position chosen while another range loads', async () => {
    const { release, calls } = serve({}, (u) => start(u) === OCTOBER.from && pathOf(u) === 'records');
    render(InsightsPage);
    await screen.findByRole('region', { name: 'Taste' });
    range.set(OCTOBER);
    await settle();
    await userEvent.click(button('Time'));
    await settle();
    expect(calls('genres').map(start)).toEqual(['2026-11-26', OCTOBER.from]);
    await release();
    await waitFor(() => expect(button('Time')).toHaveAttribute('aria-pressed', 'true'));
    expect(calls('genres')).toHaveLength(3);
    expect(calls('genres')[2].search).toBe('?limit=10&start=2026-10-01&end=2026-11-01&sort=time');
  });

  it('keeps a position whose request fails after the range has moved on', async () => {
    const { release, calls } = serve({
      genres: (u: URL) => (u.searchParams.has('sort') && start(u) !== OCTOBER.from
        ? undefined : (BODIES.genres as (u: URL) => unknown)(u))
    }, (u) => (u.searchParams.has('sort') && start(u) !== OCTOBER.from)
      || (start(u) === OCTOBER.from && pathOf(u) === 'records'));
    render(InsightsPage);
    await screen.findByRole('region', { name: 'Taste' });
    await userEvent.click(button('Time'));
    range.set(OCTOBER);
    await settle();
    await release();
    await waitFor(() => expect(button('Time')).toHaveAttribute('aria-pressed', 'true'));
    await settle();
    expect(button('Time')).toHaveAttribute('aria-pressed', 'true');
    expect(calls('genres')).toHaveLength(3);
  });
});

describe('InsightsPage, switches under failing and replaced loads', () => {
  const button = (name: string) => screen.getByRole('button', { name });
  const byTime = (u: URL) => u.searchParams.has('sort');
  const genre = (name: string) => (
    { genres: [{ genre: name, listens: 4, seconds: 60, artists: 1 }], artists: 1, tagged_artists: 1 }
  );

  it('drops the answer of a switch that was pressed back', async () => {
    const { release, calls } = serve({
      genres: (u: URL) => genre(byTime(u) ? 'by time' : 'by listens')
    }, byTime);
    render(InsightsPage);
    await screen.findByRole('link', { name: 'by listens' });
    await userEvent.click(button('Time'));
    await userEvent.click(button('Listens'));
    await release();
    await settle();
    expect(button('Listens')).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('link', { name: 'by listens' })).toBeInTheDocument();
    expect(calls('genres')).toHaveLength(2);
  });

  it('asks the next range with a position chosen during a load that failed', async () => {
    const { release, calls } = serve({
      records: (u: URL) => (start(u) === OCTOBER.from ? undefined : RECORDS)
    }, (u) => start(u) === OCTOBER.from && pathOf(u) === 'records');
    render(InsightsPage);
    await screen.findByRole('region', { name: 'Taste' });
    range.set(OCTOBER);
    await settle();
    await userEvent.click(button('Time'));
    await release();
    await screen.findByText(/^Could not load/);
    range.set(NOVEMBER);
    await waitFor(() => expect(button('Time')).toHaveAttribute('aria-pressed', 'true'));
    expect(calls('genres').map((u) => [start(u), u.searchParams.get('sort')])).toEqual([
      ['2026-11-26', null], [OCTOBER.from, null], [NOVEMBER.from, 'time']
    ]);
  });

  it('drops the answer to a switch of the share before', async () => {
    const { release, calls } = serve({
      genres: (u: URL) => genre(u.pathname.includes('/one/') ? 'of one' : 'of two')
    }, (u) => byTime(u) && u.pathname.includes('/one/'));
    const { rerender } = render(InsightsPage, { props: { token: 'one' } });
    await screen.findByRole('link', { name: 'of one' });
    await userEvent.click(button('Time'));
    await rerender({ token: 'two' });
    await screen.findByRole('link', { name: 'of two' });
    await release();
    await settle();
    expect(screen.getByRole('link', { name: 'of two' })).toBeInTheDocument();
    expect(calls('genres')).toHaveLength(3);
  });
});

describe('InsightsPage, expired sign-in', () => {
  /** From now on `path` and the check of the sign-in are refused. */
  function expire(path: string) {
    const answer = globalThis.fetch;
    vi.stubGlobal('fetch', vi.fn(async (input: string) =>
      ([path, 'me'].includes(pathOf(new URL(input, 'http://localhost')))
        ? new Response(null, { status: 401 }) : answer(input))));
  }

  it('leaves the page to the layout when a switch is refused', async () => {
    await show();
    expire('genres');
    await userEvent.click(screen.getByRole('button', { name: 'Time' }));
    await waitFor(() => expect(get(auth).user).toBeNull());
  });

  it('leaves the page to the layout when the ridge is refused', async () => {
    serve();
    expire('clock');
    render(InsightsPage);
    await waitFor(() => expect(get(auth).user).toBeNull());
  });
});

describe('InsightsPage, shared', () => {
  it('reads the shared endpoints without range params', async () => {
    const { page, calls } = await show({}, 'tok');
    expect(page().map((u) => u.pathname + u.search).sort()).toEqual([
      '/shared/tok/album-runs?limit=10', '/shared/tok/decades', '/shared/tok/discoveries',
      '/shared/tok/genres?limit=10', '/shared/tok/habits', '/shared/tok/heatmap',
      '/shared/tok/hour-weekday', '/shared/tok/on-this-day', '/shared/tok/records',
      '/shared/tok/taste-evolution?bucket=month'
    ]);
    expect(calls('metrics-over-time')).toHaveLength(1);
    expect(calls('clock')).toHaveLength(1);
    expect(screen.getByRole('link', { name: 'synthwave' })).toHaveAttribute('href', '/s/tok/genre?genre=synthwave');
  });

  it('a shared view has no milestones', async () => {
    const { one } = await show({}, 'tok');
    expect(screen.queryByRole('progressbar')).toBeNull();
    expect(one('.meta')).not.toHaveTextContent(/listens to/);
    expect(within(chapter('Marks')).getByRole('link', { name: 'Discovery' })).toBeInTheDocument();
  });

  it('follows the narrowed range of a share and asks nothing new when its scope arrives', async () => {
    const { page, calls } = await show({}, 'tok');
    expect(page()).toHaveLength(10);
    await act(() => sharedScope.set({ span: { from: '2024-01-01', to: TODAY }, tz: 'UTC' }));
    await settle();
    expect(page()).toHaveLength(10);
    await act(() => sharedRange.set({ from: NOVEMBER.from, to: NOVEMBER.to }));
    await waitFor(() => expect(page()).toHaveLength(20));
    const outside = page().slice(10).filter((u) => !u.search.includes('start=2026-11-01&end=2026-12-01'));
    expect(outside.map((u) => u.pathname)).toEqual(['/shared/tok/on-this-day', '/shared/tok/heatmap']);
    expect(bounds(calls('heatmap'))[1]).toEqual(['2025-12-01', '2026-12-01']);
  });

  it('keeps the ridge when a scope arrives that leaves the bucket', async () => {
    const { page, calls } = await show({}, 'tok');
    await act(() => sharedScope.set({ span: { from: '2026-11-01', to: TODAY }, tz: 'UTC' }));
    await settle();
    expect(page()).toHaveLength(10);
    expect(calls('metrics-over-time')).toHaveLength(1);
  });

  it('asks again when an open share on screen moves on to another day', async () => {
    const to = (day: string) => ({ span: { from: '2026-11-01', to: day }, tz: 'UTC' });
    const { page } = await show({}, 'tok');
    sharedScope.set(to('2026-12-25'));
    sharedScope.set(to('2026-12-26'));
    await waitFor(() => expect(page()).toHaveLength(20));
  });

  it('takes today from the timezone of the share', async () => {
    vi.setSystemTime(new Date('2026-12-31T23:30:00Z'));
    auth.set({ user: null, loading: false });
    const { one } = await show({}, 'tok');
    expect(one('.sentence')).not.toHaveTextContent('2026');
    await act(() => sharedScope.set({ span: { from: '2026-01-01', to: '2027-01-01' }, tz: 'Europe/Berlin' }));
    expect(one('.sentence')).toHaveTextContent('Oct 5, 2026');
  });

  it('never shows the numbers of one share under another', async () => {
    const { release } = serve({
      records: (u: URL) => ({
        ...RECORDS, current_streak: { days: u.pathname.startsWith('/shared/one/') ? 111 : 222, start: '2026-01-01' }
      })
    }, (u) => u.pathname.startsWith('/shared/two/') && !isRidge(u));
    const { container, rerender } = render(InsightsPage, { props: { token: 'one' } });
    await waitFor(() => expect(h1()).toHaveTextContent('111'));
    await rerender({ token: 'two' });
    await settle();
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(h1()).not.toHaveTextContent('111');
    expect(container.querySelector('path.front')).toBeNull();
    expect(screen.queryByRole('region')).toBeNull();
    await release();
    await waitFor(() => expect(h1()).toHaveTextContent('222'));
  });
});

describe('InsightsPage, link to a chapter', () => {
  const scrolled: string[] = [];
  beforeEach(() => {
    scrolled.length = 0;
    Element.prototype.scrollIntoView = function () { scrolled.push(this.id); };
  });
  afterEach(() => {
    delete (Element.prototype as Partial<Element>).scrollIntoView;
  });

  it('scrolls there once, after the first data', async () => {
    location.hash = '#taste';
    const { release, page } = serve({}, () => true);
    render(InsightsPage);
    await settle();
    expect(scrolled).toEqual([]);
    await release();
    await waitFor(() => expect(scrolled).toEqual(['taste']));
    range.set(OCTOBER);
    await waitFor(() => expect(page()).toHaveLength(22));
    await release();
    await userEvent.click(screen.getByRole('button', { name: 'Time' }));
    await release();
    await settle();
    expect(scrolled).toEqual(['taste']);
  });

  it('scrolls again in another share', async () => {
    location.hash = '#marks';
    const { rerender } = await show({}, 'one');
    await rerender({ token: 'two' });
    await waitFor(() => expect(scrolled).toEqual(['marks', 'marks']));
  });

  it('stays at the top without a chapter of that name', async () => {
    location.hash = '#nowhere';
    await show();
    expect(scrolled).toEqual([]);
  });
});
