import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import Dashboard from './Dashboard.svelte';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';
import { addDays, lastDays, type Span } from '#lib/days.ts';
import { auth } from '#lib/stores/auth.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { selectedSpan } from '#lib/stores/shell.ts';
import { moveScope, sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';

const NOW = new Date('2026-12-25T12:00:00Z');
const TODAY = '2026-12-25';
const ME = { username: 'p', is_admin: false, timezone: 'UTC' };
const SEPTEMBER = { kind: 'custom', from: '2026-09-01', to: '2026-09-30' } as const;
const OCTOBER = { kind: 'custom', from: '2026-10-01', to: '2026-10-31' } as const;
const NO_HOURS = new Array<number>(24).fill(0);
const NO_DAYS = new Array<number>(7).fill(0);

const settle = () => new Promise((r) => setTimeout(r, 50));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: NOW });
  auth.set({ user: ME as never, loading: false });
  range.set({ kind: 'rolling', key: '30d' });
  sharedRange.set(null);
  sharedScope.set(null);
  clearHistory();
});
afterEach(() => {
  selectedSpan.set(null);
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('Dashboard across a range change', () => {
  const isSeptember = (u: URL) => u.searchParams.get('start') === '2026-09-01';
  const requested = (path: string) =>
    vi.mocked(fetch).mock.calls.filter(([url]) => String(url).startsWith(path));

  function answer(u: URL): unknown {
    const old = isSeptember(u);
    const bodies: Record<string, unknown> = {
      '/stats/summary': {
        total_listens: old ? 111 : 222, distinct_artists: 1, distinct_tracks: 1,
        distinct_albums: 1, total_seconds: 60
      },
      '/stats/metrics-over-time': [],
      '/stats/top-artists': [{ artist: old ? 'Old' : 'New', count: 1, image_url: null }],
      '/stats/top-tracks': [],
      '/stats/top-albums': [],
      '/stats/clock': NO_HOURS,
      '/stats/weekday': NO_DAYS,
      '/stats/recent': [],
      '/stats/sources': {
        imported: old ? 11 : 22, imported_before_live: 0, first_live: null,
        sources: [{ source: 'spotify', listens: 33 }]
      }
    };
    return bodies[u.pathname];
  }

  beforeEach(() => range.set(SEPTEMBER));

  it('ignores a response that arrives after a newer request', async () => {
    const { release } = stubDeferredFetch(answer, isSeptember);
    render(Dashboard);
    await waitFor(() => expect(requested('/stats/summary')).toHaveLength(1));
    range.set(OCTOBER);
    await screen.findByText('222');
    release();
    await settle();
    expect(screen.getByText('222')).toBeInTheDocument();
    expect(screen.queryByText('111')).toBeNull();
    expect(screen.getByRole('link', { name: 'New' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Old' })).toBeNull();
  });

  it('ignores the import note of a range it has left', async () => {
    const { release } = stubDeferredFetch(
      answer, (u) => isSeptember(u) && u.pathname === '/stats/sources'
    );
    render(Dashboard);
    await waitFor(() => expect(requested('/stats/sources')).toHaveLength(1));
    range.set(OCTOBER);
    await screen.findByText(/^22 of these listens/);
    release();
    await settle();
    expect(screen.getByText(/^22 of these listens/)).toBeInTheDocument();
    expect(screen.queryByText(/^11 of these listens/)).toBeNull();
  });

  it('hides the old import note with the old numbers, but keeps its place', async () => {
    const { release } = stubDeferredFetch(
      answer, (u) => !isSeptember(u) && u.pathname === '/stats/sources'
    );
    render(Dashboard);
    expect(await screen.findByText(/^11 of these listens/)).toBeVisible();
    range.set(OCTOBER);
    await screen.findByText('222');
    expect(screen.getByText(/of these listens/)).not.toBeVisible();
    expect(screen.queryByRole('link', { name: 'Imports' })).toBeNull();
    release();
    expect(await screen.findByText(/^22 of these listens/)).toBeVisible();
    expect(screen.getByRole('link', { name: 'Imports' })).toBeInTheDocument();
  });

  it.each([
    ['has no imports', { imported: 0, imported_before_live: 0, first_live: null, sources: [] }],
    ['fails', undefined]
  ])('takes the import note away when the new answer %s', async (_, sources) => {
    const { release } = stubDeferredFetch(
      (u) => (!isSeptember(u) && u.pathname === '/stats/sources' ? sources : answer(u)),
      (u) => !isSeptember(u) && u.pathname === '/stats/sources'
    );
    render(Dashboard);
    await screen.findByText(/^11 of these listens/);
    range.set(OCTOBER);
    await screen.findByText('222');
    expect(screen.getByText(/of these listens/)).not.toBeVisible();
    release();
    await waitFor(() => expect(screen.queryByText(/of these listens/)).toBeNull());
  });

  it('shows a good range after a failed one', async () => {
    const failing = (u: URL) => u.searchParams.get('start') === '2026-10-01';
    stubDeferredFetch((u) => (failing(u) ? undefined : answer(u)), () => false);
    render(Dashboard);
    await screen.findByText('111');
    range.set(OCTOBER);
    await screen.findByText('Could not load your stats. Please try again.');
    range.set({ kind: 'custom', from: '2026-11-01', to: '2026-11-30' });
    expect(await screen.findByText('222')).toBeInTheDocument();
    expect(screen.queryByText('Could not load your stats. Please try again.')).toBeNull();
    expect(screen.getByRole('link', { name: 'New' })).toBeInTheDocument();
  });

  it('asks once, with the bucket of the new range', async () => {
    range.set({ kind: 'custom', from: '2025-09-01', to: '2026-08-31' });
    stubDeferredFetch(answer, () => false);
    render(Dashboard);
    await screen.findByText('222');
    expect(requested('/stats/metrics-over-time?bucket=week')).toHaveLength(3);

    vi.mocked(fetch).mockClear();
    range.set(OCTOBER);
    await settle();
    expect(requested('/stats/metrics-over-time?bucket=day')).toHaveLength(3);
    expect(requested('/stats/metrics-over-time')).toHaveLength(3);
    expect(requested('/stats/summary')).toHaveLength(1);
  });

  it('says so when a new range is refused although the sign-in holds', async () => {
    stubFetch((_, url) => {
      const u = new URL(url, 'http://localhost');
      if (u.pathname === '/auth/me') return Response.json(ME);
      if (u.searchParams.get('start') === '2026-10-01') return new Response(null, { status: 401 });
      const body = answer(u);
      return body === undefined ? new Response(null, { status: 404 }) : Response.json(body);
    });
    render(Dashboard);
    await screen.findByText('111');
    range.set(OCTOBER);
    expect(await screen.findByText('Could not load your stats. Please try again.')).toBeInTheDocument();
    expect(screen.queryByText('111')).toBeNull();
  });

  it('keeps the old numbers and the dimmed old ridge until the new data is there', async () => {
    const points = (u: URL) => (isSeptember(u) ? [day('2026-09-10', 5)] : [day('2026-10-20', 8)]);
    const { release } = stubDeferredFetch(
      (u) => (u.pathname === '/stats/metrics-over-time' ? points(u) : answer(u)), (u) => !isSeptember(u)
        && u.searchParams.get('start') === '2026-10-01'
    );
    const { container } = render(Dashboard);
    await screen.findByText('111');
    const ridge = () => container.querySelector('path.front')!.getAttribute('d');
    const old = ridge();
    const marked = screen.getByText('Thu, Sep 10');

    range.set(OCTOBER);
    await settle();
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(container.querySelector('.ridge')).toHaveClass('loading');
    expect(ridge()).toBe(old);
    expect(marked).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('111 songs');
    expect(screen.getByText(/Mostly/)).toHaveTextContent('Mostly Old.');
    expect(screen.getByRole('link', { name: 'Old' })).toBeInTheDocument();

    release();
    await screen.findByText('222');
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false');
    expect(vertices(container.querySelector('path.front'))).toBe(31);
    expect(screen.getByText('Tue, Oct 20')).toBeInTheDocument();
  });

  it('names the range of the numbers on screen while another one loads', async () => {
    const { release } = stubDeferredFetch(answer, () => true);
    const publish = (span: Span) => act(() => selectedSpan.set({ span, today: TODAY }));
    const known = { from: '2026-03-05', to: TODAY };
    await history(known);
    range.set({ kind: 'rolling', key: '365d' });
    const { container } = render(Dashboard);
    const dates = () => container.querySelector('.eyebrow')!.textContent;
    await publish(known);
    expect(dates()).toBe('overview · mar 5 – dec 25');
    release();
    await screen.findByText('222');

    range.set(OCTOBER);
    await publish({ from: OCTOBER.from, to: OCTOBER.to });
    await settle();
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(dates()).toBe('overview · mar 5 – dec 25');
    release();
    await waitFor(() => expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false'));
    expect(dates()).toBe('overview · oct 1 – oct 31');
  });

  it('changes number and moon together when the metric changes while loading', async () => {
    const { release } = stubDeferredFetch(
      (u) => (u.pathname === '/stats/metrics-over-time' ? [day('2026-09-10', 5)] : answer(u)),
      (u) => u.searchParams.get('start') === '2026-10-01'
    );
    const { container } = render(Dashboard);
    await screen.findByText('busiest day · 5 songs');
    range.set(OCTOBER);
    await settle();
    await userEvent.click(screen.getByRole('radio', { name: 'time' }));
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('1m listened');
    expect(screen.getByText('busiest day · 16m')).toBeInTheDocument();
    release();
  });

  it('keeps the metric across a range change', async () => {
    stubDeferredFetch(answer, () => false);
    render(Dashboard);
    await screen.findByText('111');
    await userEvent.click(screen.getByRole('radio', { name: 'artists' }));
    range.set(OCTOBER);
    await screen.findByRole('link', { name: 'New' });
    expect(screen.getByRole('radio', { name: 'artists' })).toBeChecked();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('1 artist');
  });
});

const day = (date: string, listens: number, over = {}) =>
  ({ period: `${date}T00:00:00`, listens, artists: 1, albums: 1, seconds: listens * 200, ...over });

const vertices = (path: Element | null) => path?.getAttribute('d')?.match(/[ML]/g)?.length ?? 0;

const SUMMARY = {
  total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
};
const NOTHING = {
  total_listens: 0, distinct_artists: 0, distinct_tracks: 0, distinct_albums: 0, total_seconds: 0
};

type Body = unknown | ((url: URL) => unknown);

/** Every request of the page is answered; a function answers by the query. */
function serve(over: Record<string, Body> = {}, base = '/stats') {
  const bodies: Record<string, Body> = {
    summary: SUMMARY, 'metrics-over-time': [], 'top-artists': [], 'top-tracks': [], 'top-albums': [],
    clock: NO_HOURS, weekday: NO_DAYS, recent: [], ...over
  };
  const seen = stubFetch((_, url) => {
    const u = new URL(url, 'http://localhost');
    const body = bodies[u.pathname.replace(`${base}/`, '')];
    const value = typeof body === 'function' ? body(u) : body;
    return value === undefined ? new Response(null, { status: 404 }) : Response.json(value);
  });
  return {
    calls: (path: string) =>
      seen.map((s) => new URL(s.split(' ')[1], 'http://localhost')).filter((u) => u.pathname === `${base}/${path}`)
  };
}

async function show(over: Record<string, Body> = {}, token?: string) {
  const api = serve(over, token ? `/shared/${token}` : '/stats');
  const view = render(Dashboard, { props: { token } });
  await waitFor(() =>
    expect(view.container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false'));
  return { ...view, ...api, one: (selector: string) => view.container.querySelector(selector) };
}

const h1 = () => screen.getByRole('heading', { level: 1 });
const choose = (name: string) => userEvent.click(screen.getByRole('radio', { name }));

function history(span: Span) {
  const fetchPage = globalThis.fetch;
  const days = [span.from, span.to].map((d) => ({ period: `${d}T00:00:00`, count: 3 }));
  vi.stubGlobal('fetch', vi.fn(async () => Response.json(days)));
  const loaded = loadHistory(undefined, { last: span.to });
  vi.stubGlobal('fetch', fetchPage);
  return act(() => loaded);
}

describe('Dashboard', () => {
  it('shows the number, the sentence and the top lists', async () => {
    mockApi({
      '/stats/summary': SUMMARY,
      '/stats/metrics-over-time': [],
      '/stats/top-artists': [{ artist: 'Daft Punk', count: 10, image_url: null }],
      '/stats/top-tracks': [{ track: 'Aerodynamic', artist: 'Daft Punk', count: 6 }],
      '/stats/top-albums': [{ album: 'Discovery', artist: 'Daft Punk', count: 8, image_url: null }],
      '/stats/clock': NO_HOURS.map((_, h) => (h === 20 ? 9 : 0)),
      '/stats/weekday': [0, 0, 0, 0, 0, 9, 0],
      '/stats/recent': []
    });
    const { container } = render(Dashboard);
    await waitFor(() => expect(h1()).toHaveTextContent('42 songs'));
    expect(container.querySelector('.sentence'))
      .toHaveTextContent('Mostly Saturdays, around 8 pm. Mostly Daft Punk.');
    expect(container.querySelector('.meta')).toHaveTextContent('2h 0m listened · 5 artists · 8 albums');
    expect(screen.getByRole('link', { name: 'Daft Punk' })).toHaveAttribute('href', '/artist?artist=Daft+Punk');
    expect(screen.getByRole('link', { name: /Aerodynamic/ })).toBeInTheDocument();
    expect(within(screen.getByTestId('wall')).getByRole('link', { name: /Discovery/ })).toBeInTheDocument();
    for (const [title, href] of [
      ['Top albums', '/albums'], ['Top artists', '/artists'], ['Top tracks', '/tracks']
    ]) {
      const head = screen.getByRole('heading', { level: 2, name: title }).parentElement!;
      expect(within(head).getByRole('link')).toHaveAttribute('href', href);
    }
    expect(screen.getByRole('heading', { level: 2, name: 'Rhythm' })).toBeInTheDocument();
  });

  it('asks for the albums and for the two previous periods', async () => {
    const { calls } = await show();
    expect(calls('top-albums').map((u) => u.searchParams.get('limit'))).toEqual(['20']);
    const spans = calls('metrics-over-time').map((u) => [u.searchParams.get('start'), u.searchParams.get('end')]);
    expect(spans).toHaveLength(3);
    expect(spans).toContainEqual(['2026-11-26', null]);
    expect(spans).toContainEqual(['2026-10-27', '2026-11-26']);
    expect(spans).toContainEqual(['2026-09-27', '2026-10-27']);
  });

  it('shows the first ten albums that have a name', async () => {
    const albums = Array.from({ length: 14 }, (_, i) => ({
      album: i === 1 ? null : `Album ${i}`, artist: 'Daft Punk', count: 50 - i, image_url: null
    }));
    await show({ 'top-albums': albums });
    const tiles = within(screen.getByTestId('wall')).getAllByRole('link');
    expect(tiles).toHaveLength(10);
    expect(tiles[1]).toHaveAccessibleName(/^Album 2 by/);
  });

  it('says so in place of a wall without named albums', async () => {
    await show({ 'top-albums': [{ album: null, artist: 'Daft Punk', count: 2, image_url: null }] });
    expect(screen.queryByTestId('wall')).toBeNull();
    const section = screen.getByRole('heading', { name: 'Top albums' }).closest('section')!;
    expect(within(section).getByText('No data yet.')).toBeInTheDocument();
  });

  it('switches the metric without loading again', async () => {
    const { one } = await show();
    const before = vi.mocked(fetch).mock.calls.length;
    await choose('time');
    expect(h1()).toHaveTextContent('2h 0m listened');
    expect(one('.meta')).toHaveTextContent('42 songs · 5 artists · 8 albums');
    await choose('artists');
    expect(h1()).toHaveTextContent('5 artists');
    expect(one('.meta')).toHaveTextContent('42 songs · 2h 0m listened · 8 albums');
    expect(vi.mocked(fetch).mock.calls).toHaveLength(before);
  });

  it('draws the ridge and the moon of the selected metric', async () => {
    range.set(SEPTEMBER);
    const { one } = await show({
      'metrics-over-time': (u: URL) => u.searchParams.get('start') === '2026-09-01'
        ? [day('2026-09-05', 9, { seconds: 60 }), day('2026-09-20', 3, { seconds: 3600 })] : []
    });
    expect(screen.getByText('Sat, Sep 5')).toBeInTheDocument();
    expect(screen.getByText('busiest day · 9 songs')).toBeInTheDocument();
    const songs = one('path.front')!.getAttribute('d');
    await choose('time');
    expect(screen.getByText('Sun, Sep 20')).toBeInTheDocument();
    expect(screen.getByText('busiest day · 1h 0m')).toBeInTheDocument();
    expect(one('path.front')!.getAttribute('d')).not.toBe(songs);
  });

  describe('the value of each bucket', () => {
    const rows = () =>
      within(screen.getByRole('list', { name: 'Values in the chart' })).getAllByRole('listitem').map((li) => li.textContent);
    // jsdom draws the head 1224 px wide, and has no PointerEvent
    const point = (head: Element, x: number) =>
      fireEvent(head, new MouseEvent('pointermove', { bubbles: true, clientX: x, clientY: 300 }));

    it('is in the tooltip and in the hidden list, for the selected metric', async () => {
      range.set(OCTOBER);
      const { one } = await show({
        'metrics-over-time': (u: URL) =>
          u.searchParams.get('start') === '2026-10-01' ? [day('2026-10-20', 3, { seconds: 3600 })] : []
      });
      expect(rows()).toHaveLength(31);
      expect(rows()[18]).toBe('19 Oct 2026: 0 songs');
      expect(rows()[19]).toBe('20 Oct 2026: 3 songs');
      await point(one('.page-head')!, (19 / 30) * 1224);
      expect(one('.tip')).toHaveTextContent('20 Oct 2026 3 songs');
      await choose('time');
      expect(rows()[19]).toBe('20 Oct 2026: 1h 0m');
      await point(one('.page-head')!, (19 / 30) * 1224);
      expect(one('.tip')).toHaveTextContent('20 Oct 2026 1h 0m');
    });

    it('is an hour where the ridge is drawn from the clock', async () => {
      range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-20' });
      const { one } = await show({ clock: NO_HOURS.map((_, h) => (h === 20 ? 30 : 1)) });
      expect(rows()).toHaveLength(24);
      expect(rows()[20]).toBe('8 pm: 30 songs');
      await point(one('.page-head')!, (20 / 23) * 1224);
      expect(one('.tip')).toHaveTextContent('8 pm 30 songs');
    });
  });

  it('is one radio group with one tab stop and arrow keys', async () => {
    await show();
    const group = screen.getByRole('radiogroup', { name: 'Metric' });
    expect(within(group).getAllByRole('radio')).toHaveLength(3);
    expect(within(group).getByRole('radio', { name: 'songs' })).toBeChecked();
    within(group).getByRole('radio', { name: 'songs' }).focus();
    await userEvent.keyboard('{ArrowRight}');
    expect(within(group).getByRole('radio', { name: 'time' })).toHaveFocus();
    expect(h1()).toHaveTextContent('2h 0m listened');
    await userEvent.tab();
    expect(screen.getByRole('button', { name: 'Stat card' })).toHaveFocus();
  });

  describe('change against the previous period', () => {
    const against = (listens: number, previous: object | null) =>
      ({ summary: { ...SUMMARY, total_listens: listens, previous: previous && { ...SUMMARY, ...previous } } });

    it('shows the change against the previous period', async () => {
      const up = await show(against(110, { total_listens: 100 }));
      expect(screen.getByText('+10 % vs. previous')).toHaveClass('up');
      up.unmount();
      await show(against(90, { total_listens: 100 }));
      expect(screen.getByText('−10 % vs. previous')).toHaveClass('down');
    });

    it('compares the selected metric', async () => {
      const { one } = await show(against(110, {
        total_listens: 100, distinct_artists: 5, total_seconds: 0
      }));
      await choose('artists');
      expect(one('.meta')).toHaveTextContent(/±0 % vs\. previous$/);
      expect(one('.meta .up, .meta .down')).toBeNull();
      await choose('time');
      expect(screen.queryByText(/vs\. previous/)).toBeNull();
    });

    it.each([{ total_listens: 0 }, null])('shows no change against %j', async (previous) => {
      await show(against(42, previous));
      expect(screen.queryByText(/vs\. previous/)).toBeNull();
    });
  });

  it('says so when nothing was played', async () => {
    const { one } = await show({ summary: NOTHING });
    expect(screen.getByText('Nothing played in this range.')).toBeInTheDocument();
    expect(h1()).toHaveTextContent('0 songs');
    expect(one('.moon-label')).toBeNull();
    expect(vertices(one('path.front'))).toBe(30);
    expect(screen.queryByRole('button', { name: 'Stat card' })).toBeNull();
    expect(screen.queryByRole('radiogroup')).toBeNull();
    expect(screen.queryByRole('heading', { level: 2 })).toBeNull();
  });

  it('draws a flat ridge for an account without any listens', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { one } = await show({ summary: NOTHING });
    expect(vertices(one('path.front'))).toBe(24);
    expect(one('.moon-label')).toBeNull();
  });

  it('says nothing about the numbers before they are there', async () => {
    const { release } = stubDeferredFetch(() => undefined, () => true);
    const { container } = render(Dashboard);
    await settle();
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(container).not.toHaveTextContent(/\d songs|Nothing played|No data yet/);
    expect(screen.queryByRole('radiogroup')).toBeNull();
    release();
  });

  describe('previous periods', () => {
    const NEAR = '2026-10-27';
    const FAR = '2026-09-27';
    /** The front peaks at its end, so its low left end leaves room for the label of the nearer ridge. */
    const periods = (near: unknown[], far: unknown[]) => ({
      'metrics-over-time': (u: URL) => {
        const start = u.searchParams.get('start');
        return start === NEAR ? near : start === FAR ? far : [day('2026-12-24', 20)];
      }
    });

    it('stand behind the ridge on the scale of the nearer one', async () => {
      const { container, one } = await show(periods([day('2026-11-20', 40)], [day('2026-10-01', 10)]));
      expect(container.querySelectorAll('path.behind')).toHaveLength(2);
      expect(screen.getByText('previous 30 days')).toBeInTheDocument();
      const top = Math.min(...one('path.front')!.getAttribute('d')!.match(/,[\d.]+/g)!.map((y) => +y.slice(1)));
      expect(top).toBe(424 - 252 / 2);
    });

    it('are as long as the past days of a range that ends in the future', async () => {
      range.set({ kind: 'custom', from: '2026-12-01', to: '2026-12-31' });
      const { one, calls } = await show({
        'metrics-over-time': (u: URL) =>
          [day(u.searchParams.get('start') === '2026-12-01' ? '2026-12-24' : '2026-11-20', 20)]
      });
      expect(vertices(one('path.front'))).toBe(25);
      expect(calls('metrics-over-time').map((u) => u.searchParams.get('start')).sort())
        .toEqual(['2026-10-12', '2026-11-06', '2026-12-01']);
      expect(vertices(one('path.behind:not(.far)'))).toBe(25 + 2);
      expect(screen.getByText('previous 25 days')).toBeInTheDocument();
    });

    it('draws no ridge behind for a previous period without listens', async () => {
      const { one } = await show(periods([], []));
      expect(one('path.front')).not.toBeNull();
      expect(one('path.behind')).toBeNull();
    });

    it('a silent nearer period leaves the farther one in its place, without a label', async () => {
      const { container, one } = await show(periods([], [day('2026-10-01', 10)]));
      expect(container.querySelectorAll('path.behind')).toHaveLength(1);
      expect(one('path.behind')).toHaveClass('far');
      expect(screen.queryByText(/^previous/)).toBeNull();
    });

    it('fills the silent days of a period behind', async () => {
      const { one } = await show(periods([day('2026-11-20', 40)], []));
      // the area closes with two more corners
      expect(vertices(one('path.behind'))).toBe(30 + 2);
    });

    it('that cannot be loaded leave the page as it is', async () => {
      const { one } = await show({
        'metrics-over-time': (u: URL) => (u.searchParams.has('end') ? undefined : [day('2026-12-24', 20)])
      });
      expect(h1()).toHaveTextContent('42 songs');
      expect(one('path.front')).not.toBeNull();
      expect(one('path.behind')).toBeNull();
    });
  });

  it('fills the days without listens in the range', async () => {
    range.set(SEPTEMBER);
    const { one } = await show({ 'metrics-over-time': [day('2026-09-03', 5), day('2026-09-20', 2)] });
    expect(vertices(one('path.front'))).toBe(30);
  });

  it('follows a history that arrives after the data, without loading again', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { one, calls } = await show({
      'metrics-over-time': [day('2025-06-01', 5), day('2026-09-01', 2)]
    });
    expect(vertices(one('path.front'))).toBe(16);
    await history({ from: '2024-06-10', to: TODAY });
    expect(vertices(one('path.front'))).toBe(31);
    expect(calls('summary')).toHaveLength(1);
  });

  it.each([
    ['before the data', true],
    ['after the data', false]
  ])('asks only for the ridge again when a short history arrives %s', async (_, early) => {
    range.set({ kind: 'rolling', key: 'all' });
    const api = serve({
      sources: { imported: 0, imported_before_live: 0, first_live: null, sources: [] }
    });
    const { container } = render(Dashboard);
    const idle = () => waitFor(() =>
      expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false'));
    if (!early) {
      await idle();
      await waitFor(() => expect(api.calls('sources')).toHaveLength(1));
    }
    await history({ from: '2026-01-01', to: TODAY });
    await settle();
    await idle();
    expect(api.calls('metrics-over-time').map((u) => u.searchParams.get('bucket'))).toEqual(['month', 'week']);
    const others = [
      'summary', 'top-artists', 'top-tracks', 'top-albums', 'clock', 'weekday', 'recent', 'sources'
    ];
    for (const path of others) expect(api.calls(path), path).toHaveLength(1);
  });

  it('keeps the headline on its side when the metric or the history changes', async () => {
    const { one } = await show({
      'metrics-over-time': [day('2026-11-30', 9, { seconds: 60 }), day('2026-12-20', 3, { seconds: 3600 })]
    });
    const side = () => (one('.page-head') as HTMLElement).dataset.flip;
    expect(side()).toBe('right');
    await choose('time');
    expect(side()).toBe('right');
    await history({ from: '2024-06-10', to: TODAY });
    expect(side()).toBe('right');
  });

  it('does not load again when the selected span is published again', async () => {
    const { calls, one } = await show();
    for (let i = 0; i < 2; i++) await act(() => selectedSpan.set({ span: lastDays(30, TODAY), today: TODAY }));
    await settle();
    expect(calls('summary')).toHaveLength(1);
    expect(one('.eyebrow')).toHaveTextContent('overview · nov 26 – dec 25');
  });

  it.each([
    ['the clock moves on within the day', () => {
      vi.setSystemTime(new Date(NOW.getTime() + 5 * 60_000));
      refreshNow();
    }],
    ['the history arrives', () => history({ from: '2024-06-10', to: TODAY })],
    ['the same range is picked again', () => range.set({ kind: 'rolling', key: '30d' })]
  ])('does not load again when %s', async (_, change) => {
    const { calls } = await show();
    await act(change);
    await settle();
    expect(calls('summary')).toHaveLength(1);
    expect(calls('metrics-over-time')).toHaveLength(3);
  });

  it('names the year of a busiest day outside the current one', async () => {
    range.set({ kind: 'custom', from: '2025-09-01', to: '2025-09-30' });
    await show({ 'metrics-over-time': [day('2025-09-05', 5)] });
    expect(screen.getByText('Fri, Sep 5, 2025')).toBeInTheDocument();
  });

  it('shows the note and no moon for the time metric without durations', async () => {
    const { one } = await show({
      summary: { ...SUMMARY, total_seconds: 0, unknown_duration_listens: 42 },
      'metrics-over-time': [day('2026-12-24', 42, { seconds: 0 })]
    });
    expect(one('.moon-label')).not.toBeNull();
    await choose('time');
    expect(screen.getByText('resolving the durations of these listens…')).toBeInTheDocument();
    expect(one('.moon-label')).toBeNull();
  });

  describe('ranges of one or two days', () => {
    const HOURS = NO_HOURS.map((_, h) => (h === 20 ? 30 : 1));

    it('draws a one-day range from the clock', async () => {
      range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-20' });
      const { one, calls } = await show({ clock: HOURS, 'metrics-over-time': [day('2026-12-20', 42)] });
      expect(calls('metrics-over-time').length).toBeLessThanOrEqual(1);
      expect(vertices(one('path.front'))).toBe(24);
      expect(screen.getByText('8 pm', { selector: '.moon-label b' })).toBeInTheDocument();
      expect(screen.getByText('busiest hour · 30 songs')).toBeInTheDocument();
      const ridge = one('path.front')!.getAttribute('d');
      await choose('time');
      expect(h1()).toHaveTextContent('2h 0m listened');
      expect(one('path.front')!.getAttribute('d')).toBe(ridge);
      expect(screen.getByText('busiest hour · 30 songs')).toBeInTheDocument();
    });

    it('draws all time of a two-day-old account from the clock', async () => {
      range.set({ kind: 'rolling', key: 'all' });
      const { one } = await show({ clock: HOURS, 'metrics-over-time': [day('2026-12-01', 42)] });
      await history({ from: addDays(TODAY, -1), to: TODAY });
      await waitFor(() => expect(vertices(one('path.front'))).toBe(24));
      expect(screen.getByText('busiest hour · 30 songs')).toBeInTheDocument();
    });

    it('draws a year of a ten-day-old account from the clock, because it has two weeks', async () => {
      range.set({ kind: 'rolling', key: '365d' });
      const { one } = await show({ clock: HOURS, 'metrics-over-time': [day('2026-12-14', 20), day('2026-12-21', 22)] });
      await history({ from: addDays(TODAY, -9), to: TODAY });
      expect(vertices(one('path.front'))).toBe(24);
      expect(screen.getByText('busiest hour · 30 songs')).toBeInTheDocument();
    });

    it('draws all time with two months and no history from the clock', async () => {
      range.set({ kind: 'rolling', key: 'all' });
      const { one } = await show({ clock: HOURS, 'metrics-over-time': [day('2026-11-01', 20), day('2026-12-01', 22)] });
      expect(vertices(one('path.front'))).toBe(24);
      expect(screen.getByText('busiest hour · 30 songs')).toBeInTheDocument();
    });

    it('draws a two-day span of a share from the clock', async () => {
      sharedScope.set({ span: { from: '2026-09-01', to: '2026-09-30' }, tz: 'UTC' });
      sharedRange.set({ from: '2026-09-03', to: '2026-09-04' });
      const { one } = await show({ clock: HOURS }, 'tok');
      expect(vertices(one('path.front'))).toBe(24);
      expect(screen.getByText('busiest hour · 30 songs')).toBeInTheDocument();
    });
  });

  describe('shared', () => {
    const scope = { span: { from: '2026-09-01', to: '2026-09-30' }, tz: 'UTC' };

    it('a shared view has no change and no previous periods', async () => {
      const { calls } = await show({ summary: { ...SUMMARY, previous: { ...SUMMARY, total_listens: 21 } } }, 'tok');
      expect(h1()).toHaveTextContent('42 songs');
      expect(screen.queryByText(/vs\. previous/)).toBeNull();
      expect(calls('metrics-over-time')).toHaveLength(1);
    });

    it('fills the scope of the share, also when it arrives after the data', async () => {
      const { one } = await show({ 'metrics-over-time': [day('2026-09-10', 4), day('2026-09-14', 2)] }, 'tok');
      expect(vertices(one('path.front'))).toBe(5);
      await act(() => moveScope(scope));
      expect(vertices(one('path.front'))).toBe(30);
    });

    it('does not load again when the scope of the share arrives', async () => {
      const { calls } = await show({}, 'tok');
      await act(() => moveScope(scope));
      await settle();
      expect(calls('summary')).toHaveLength(1);
      expect(calls('metrics-over-time')).toHaveLength(1);
    });

    it.each([
      ['Europe/Berlin', '2026-12-25T23:30:00Z', '2026-11-27', 30],
      ['Pacific/Auckland', '2026-12-25T12:00:00Z', '2026-12-24', 3]
    ])('ends on the day in %s when the scope arrives after the data', async (tz, now, from, days) => {
      vi.setSystemTime(new Date(now));
      const { one } = await show({ 'metrics-over-time': [day(from, 4), day('2026-12-26', 2)] }, 'tok');
      await act(() => moveScope({ span: { from, to: '2026-12-26' }, tz }));
      expect(vertices(one('path.front'))).toBe(days);
      const rows = within(screen.getByRole('list', { name: 'Values in the chart' })).getAllByRole('listitem');
      expect(rows.at(-1)).toHaveTextContent('26 Dec 2026: 2 songs');
    });

    it('keeps the old days until the data of a moved scope is there', async () => {
      sharedScope.set(scope);
      const { release } = stubDeferredFetch(
        (u) => ({
          '/shared/tok/summary': SUMMARY, '/shared/tok/metrics-over-time': [day('2026-09-10', 4)],
          '/shared/tok/clock': NO_HOURS, '/shared/tok/weekday': NO_DAYS
        })[u.pathname] ?? (/top-|recent/.test(u.pathname) ? [] : undefined),
        () => true
      );
      const { container } = render(Dashboard, { props: { token: 'tok' } });
      const days = () => vertices(container.querySelector('path.front'));
      await settle();
      release();
      await waitFor(() => expect(days()).toBe(30));
      await act(() => moveScope({ span: { from: '2026-09-01', to: '2026-10-01' }, tz: 'UTC' }));
      await settle();
      expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
      expect(days()).toBe(30);
      release();
      await waitFor(() => expect(days()).toBe(31));
      expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false');
    });

    it('never shows the numbers of one share under another', async () => {
      const { release } = stubDeferredFetch(
        (u) => {
          const first = u.pathname.startsWith('/shared/one/');
          const path = u.pathname.split('/')[3];
          return ({
            summary: { ...SUMMARY, total_listens: first ? 111 : 222 },
            'metrics-over-time': [day('2026-09-01', 4), day('2026-09-10', 4)],
            clock: NO_HOURS, weekday: NO_DAYS, 'top-tracks': [], 'top-albums': [], recent: [],
            'top-artists': [{ artist: first ? 'Old' : 'New', count: 1, image_url: null }],
            sources: {
              imported: first ? 11 : 22, imported_before_live: 0, first_live: null,
              sources: [{ source: 'spotify', listens: 33 }]
            }
          } as Record<string, unknown>)[path];
        },
        (u) => u.pathname.startsWith('/shared/two/')
      );
      const { container, rerender } = render(Dashboard, { props: { token: 'one' } });
      expect(await screen.findByRole('link', { name: 'Old' }))
        .toHaveAttribute('href', '/s/one/artist?artist=Old');
      expect(await screen.findByText(/^11 of these listens/)).toBeVisible();

      await rerender({ token: 'two' });
      await settle();
      expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
      expect(h1()).not.toHaveTextContent('111');
      expect(container.querySelector('path.front')).toBeNull();
      expect(screen.queryByRole('link', { name: 'Old' })).toBeNull();
      expect(screen.getByText(/of these listens/)).not.toBeVisible();

      release();
      expect(await screen.findByRole('link', { name: 'New' }))
        .toHaveAttribute('href', '/s/two/artist?artist=New');
      expect(h1()).toHaveTextContent('222 songs');
    });

    it('fills the narrowed range', async () => {
      sharedScope.set(scope);
      sharedRange.set({ from: '2026-09-08', to: '2026-09-17' });
      const { one } = await show({ 'metrics-over-time': [day('2026-09-10', 4)] }, 'tok');
      expect(vertices(one('path.front'))).toBe(10);
    });

    it('links rows, tiles and headings under the share', async () => {
      await show({
        'top-artists': [{ artist: 'Daft Punk', count: 10, image_url: null }],
        'top-albums': [{ album: 'Discovery', artist: 'Daft Punk', count: 2, image_url: null }],
        recent: [{ track: 'Aerodynamic', artist: 'Daft Punk', album: null, played_at: NOW.toISOString() }]
      }, 'tok');
      const hrefs = screen.getAllByRole('link').map((a) => a.getAttribute('href')!);
      expect(hrefs.length).toBeGreaterThanOrEqual(7);
      expect(hrefs.filter((href) => !href.startsWith('/s/tok/'))).toEqual([]);
      expect(hrefs).toContain('/s/tok/history');
      expect(screen.getByRole('link', { name: 'Daft Punk' }))
        .toHaveAttribute('href', '/s/tok/artist?artist=Daft+Punk');
    });
  });

  function drawnOnCard() {
    HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
    const texts: string[] = [];
    const ctx = new Proxy({}, {
      get: (_, key) => key === 'measureText' ? (t: string) => ({ width: t.length })
        : key === 'fillText' ? (t: string) => texts.push(t) : () => ({ addColorStop: () => {} }),
      set: () => true
    });
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as never);
    return texts;
  }

  it('gives the stat card the title of the numbers on it while another range loads', async () => {
    const texts = drawnOnCard();
    await show();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
    range.set(OCTOBER);
    await userEvent.click(screen.getByRole('button', { name: 'Stat card' }));
    expect(texts.slice(0, 4)).toEqual(['LISTENING SUMMARY', 'Last 30 days', 'LISTENS', '42']);
    vi.restoreAllMocks();
  });

  it('opens the stat card with the numbers of the range', async () => {
    const texts = drawnOnCard();
    await show({
      summary: { ...SUMMARY, distinct_tracks: 31 },
      'top-artists': [{ artist: 'Daft Punk', count: 10, image_url: null }]
    });
    await userEvent.click(screen.getByRole('button', { name: 'Stat card' }));
    expect(screen.getByRole('dialog', { name: 'Stat card' })).toBeInTheDocument();
    expect(texts).toEqual([
      'LISTENING SUMMARY', 'Last 30 days', 'LISTENS', '42', 'TIME', '2h 0m', 'ARTISTS', '5',
      'TRACKS', '31', 'TOP ARTISTS', '1. Daft Punk', '10', 'tidalwave'
    ]);
    vi.restoreAllMocks();
  });

  it('says how many listens in range have no known length', async () => {
    await show({ summary: { ...SUMMARY, unknown_duration_listens: 12 } });
    expect(screen.getByText('12 listens without a known length')).toBeInTheDocument();
  });

  it('leads from the recent listens to the history', async () => {
    await show({ recent: [{ id: 1, track: 'Nightcall', artist: 'Kavinsky', album: null, played_at: NOW.toISOString() }] });
    const head = screen.getByRole('heading', { level: 2, name: 'Recent' }).parentElement!;
    expect(within(head).getByRole('link')).toHaveAttribute('href', '/history');
  });

  it("labels the clock with the user's timezone, and with local time in share mode", async () => {
    auth.set({ user: { ...ME, timezone: 'Europe/Berlin' } as never, loading: false });
    const own = await show();
    expect(screen.getByText('By hour (Europe/Berlin)')).toBeInTheDocument();
    own.unmount();
    await show({}, 'tok');
    expect(screen.getByText('By hour (local time)')).toBeInTheDocument();
  });

  const PLAYING = { track: 'Nightcall', artist: 'Kavinsky', album: 'OutRun', image_url: null };

  it('shows what is playing on the own overview', async () => {
    const { calls } = await show({ 'now-playing': PLAYING });
    expect(await screen.findByText(/now playing/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Nightcall' })).toBeInTheDocument();
    expect(calls('now-playing')).toHaveLength(1);
  });

  it('shows now playing in a share view when the share enables it', async () => {
    await show({ 'now-playing': PLAYING }, 'TOK');
    expect(await screen.findByText(/now playing/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Nightcall' })).toHaveAttribute(
      'href', '/s/TOK/track?artist=Kavinsky&track=Nightcall'
    );
  });

  it('hides now playing in a share view when the share returns null', async () => {
    const { calls } = await show({ 'now-playing': null }, 'TOK');
    await settle();
    expect(calls('now-playing')).toHaveLength(1);
    expect(screen.queryByText(/now playing/)).toBeNull();
  });

  it('notes how many listens before the first live listen come from an import', async () => {
    await show({
      sources: {
        imported: 9000, imported_before_live: 8714, first_live: '2021-07-01T08:00:00+00:00',
        sources: [{ source: 'spotify', listens: 9000 }]
      }
    });
    expect(await screen.findByText(/8,714 listens before 1 Jul 2021 come from a Spotify import/))
      .toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Imports' })).toHaveAttribute('href', '/import');
  });

  it('says nothing about imports when there are none', async () => {
    await show({ sources: { imported: 0, imported_before_live: 0, first_live: null, sources: [] } });
    await settle();
    expect(screen.queryByText(/import/)).toBeNull();
  });

  it('keeps the time of the recent listens moving', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'], now: NOW });
    const played_at = new Date(NOW.getTime() - 9 * 60_000).toISOString();
    await show({ recent: [{ id: 1, track: 'Nightcall', artist: 'Kavinsky', album: null, played_at }] });
    expect(screen.getByText('9 min ago')).toBeInTheDocument();
    await act(() => void vi.advanceTimersByTime(120_000));
    expect(screen.getByText('11 min ago')).toBeInTheDocument();
  });
});
