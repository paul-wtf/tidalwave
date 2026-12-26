import { act, render, screen, waitFor, within } from '@testing-library/svelte';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { setUrl } from '#lib/test/pageState.ts';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { lastDays } from '#lib/days.ts';
import { auth } from '#lib/stores/auth.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { selectedSpan } from '#lib/stores/shell.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';

vi.mock('$app/state', () => import('#lib/test/pageState.ts'));

import ArtistPage from './ArtistPage.svelte';

const NOW = new Date('2026-12-25T12:00:00Z');
const TODAY = '2026-12-25';
const HOURS = Array.from({ length: 24 }, (_, h) => (h === 20 ? 30 : 1));
const DAYS = [1, 1, 1, 1, 1, 9, 1];

const url = (name: string) => new URL(`http://localhost/artist?${new URLSearchParams({ artist: name })}`);
const detail = (name: string, over = {}) => ({
  artist: name, listens: 409, seconds: 94_888, rank: 1, image_url: null,
  first_listen: '2019-03-01T12:00:00Z', last_listen: '2026-11-06T12:00:00Z',
  tags: ['french house', 'disco'], hours: HOURS, weekdays: DAYS, ...over
});
const album = (name: string | null, count: number) => ({ album: name, artist: 'Daft Punk', count, image_url: null });
const ALBUMS = [album('Discovery', 8), album('Homework', 4), album('Human After All', 2)];

const bodies = (over: Record<string, unknown> = {}, name = 'Daft Punk') => ({
  artist: detail(name),
  'metrics-over-time': [],
  recent: [{ track: 'One More Time', artist: 'Daft Punk', album: 'Discovery', played_at: '2026-12-22T10:00:00Z' }],
  'top-tracks': [{ track: 'Aerodynamic', artist: 'Daft Punk', count: 6 }],
  'top-albums': ALBUMS,
  ...over
});
const routes = (prefix: string, over: Record<string, unknown> = {}) =>
  Object.fromEntries(Object.entries(bodies(over)).map(([path, body]) => [`${prefix}/${path}`, body]));

const heading = () => screen.getByRole('heading', { level: 1 });
const block = (title: string) =>
  within(screen.getByRole('heading', { level: 2, name: title }).closest('section')!);
const settle = () => new Promise((r) => setTimeout(r, 50));

async function show(over: Record<string, unknown> = {}, token?: string) {
  const api = mockApi(routes(token ? `/shared/${token}` : '/stats', over));
  const view = render(ArtistPage, { token });
  await waitFor(() => expect(heading()).toBeInTheDocument());
  return { ...view, ...api, one: (selector: string) => view.container.querySelector(selector) };
}
const vertices = (path: Element | null) => path?.getAttribute('d')?.match(/[ML]/g)?.length ?? 0;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: NOW });
  setUrl(url('Daft Punk'));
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
});

describe('ArtistPage', () => {
  it('opens with name, plays and rank', async () => {
    const { one } = await show();
    expect(heading()).toHaveTextContent(/^Daft Punk$/);
    expect(one('.sentence')).toHaveTextContent(/^409 plays, .+ Number 1 in this range\.$/);
    expect(screen.getByText('first heard 1 Mar 2019 · last heard 6 Nov 2026')).toBeInTheDocument();
  });

  it('links the tags to their genre pages', async () => {
    const { one } = await show();
    expect(screen.getByRole('link', { name: 'french house' })).toHaveAttribute('href', '/genre?genre=french+house');
    expect(screen.getByRole('link', { name: 'disco' })).toHaveAttribute('href', '/genre?genre=disco');
    expect(one('.tag-pill')).toBeNull();
  });

  it('has no row for tags without tags', async () => {
    const { one } = await show({ artist: detail('Daft Punk', { tags: [] }) });
    expect(one('.tags')).toBeNull();
  });

  it('has no bucket switch', async () => {
    await show();
    expect(screen.queryByRole('button', { name: /^(day|week|month)$/i })).toBeNull();
  });

  it('lists top tracks by name and recent plays, with links', async () => {
    await show();
    expect(block('Top tracks').getByRole('link', { name: 'Aerodynamic' }))
      .toHaveAttribute('href', '/track?artist=Daft+Punk&track=Aerodynamic');
    expect(block('Top tracks').getByRole('link', { name: /on Spotify/ })).toBeInTheDocument();
    expect(block('Recent').getByRole('link', { name: 'One More Time by Daft Punk, 3 days ago' }))
      .toBeInTheDocument();
    expect(block('Recent').getByRole('link', { name: 'View all →' }))
      .toHaveAttribute('href', '/history?artist=Daft+Punk');
  });

  it('shows the rhythm only with timing data', async () => {
    const { unmount } = await show();
    expect(screen.getByRole('heading', { name: 'Rhythm' })).toBeInTheDocument();
    unmount();
    await show({ artist: detail('Daft Punk', { hours: undefined, weekdays: undefined }) });
    expect(screen.queryByRole('heading', { name: 'Rhythm' })).toBeNull();
  });

  describe('the albums', () => {
    const tile = () => block('Top albums').queryByRole('link', { name: /plays?$/ });
    const rows = () => block('Top albums').queryAllByRole('listitem').map((row) => ({
      rank: row.querySelector('.rank')!.textContent,
      name: row.querySelector('.name')!.textContent,
      bar: row.querySelector<HTMLElement>('.fill')!.style.width
    }));

    it('features the top album and lists the others', async () => {
      await show();
      expect(tile()).toHaveAccessibleName('Discovery by Daft Punk, 8 plays');
      expect(rows()).toEqual([
        { rank: '2', name: 'Homework', bar: '50%' },
        { rank: '3', name: 'Human After All', bar: '25%' }
      ]);
    });

    it('keeps an unnamed group on top as a row and features the first named one', async () => {
      await show({ 'top-albums': [album(null, 10), album('Discovery', 8), album('Homework', 4)] });
      expect(tile()).toHaveAccessibleName('Discovery by Daft Punk, 8 plays');
      expect(within(tile()!).getByTestId('rank')).toHaveTextContent('2');
      expect(rows()).toEqual([
        { rank: '1', name: 'Unknown album', bar: '100%' },
        { rank: '3', name: 'Homework', bar: '40%' }
      ]);
    });

    it('is the tile alone with one album', async () => {
      await show({ 'top-albums': [album('Discovery', 8)] });
      expect(tile()).toBeInTheDocument();
      expect(rows()).toEqual([]);
      expect(screen.queryByText('No data yet.')).toBeNull();
    });

    it('is rows only without a named album', async () => {
      await show({ 'top-albums': [album(null, 10)] });
      expect(tile()).toBeNull();
      expect(rows()).toEqual([{ rank: '1', name: 'Unknown album', bar: '100%' }]);
    });
  });

  it('says so without plays in the range, and draws a flat ridge', async () => {
    const { one } = await show({
      artist: detail('Daft Punk', {
        listens: 0, seconds: 0, rank: null, hours: HOURS.map(() => 0), weekdays: DAYS.map(() => 0)
      }),
      'top-tracks': [], 'top-albums': [], recent: []
    });
    expect(one('.sentence')).toHaveTextContent(/^No plays in this range\.$/);
    const heights = [...one('path.front')!.getAttribute('d')!.matchAll(/[ML][\d.]+,([\d.]+)/g)].map((m) => m[1]);
    expect(heights).toHaveLength(30);
    expect(new Set(heights).size).toBe(1);
    expect(screen.getByText(/^first heard/)).toBeInTheDocument();
    expect(screen.queryByRole('heading', { level: 2 })).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
  });

  it('draws a range of one day from the clock', async () => {
    range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-20' });
    const { one } = await show();
    expect(vertices(one('path.front'))).toBe(24);
    const values = within(screen.getByRole('list', { name: 'Values in the chart' })).getAllByRole('listitem');
    expect(values[20]).toHaveTextContent('8 pm: 30 songs');
  });

  it('says how many listens have no known length', async () => {
    await show({ artist: detail('Daft Punk', { unknown_duration_listens: 34 }) });
    expect(screen.getByText('34 listens without a known length')).toBeInTheDocument();
  });

  it('names no time while durations resolve', async () => {
    const { one } = await show({ artist: detail('Daft Punk', { seconds: 0 }) });
    expect(one('.sentence')).toHaveTextContent(/^409 plays\. Number 1 in this range\.$/);
    expect(screen.getByText('resolving the durations of these listens…')).toBeInTheDocument();
  });

  it('shows the not-found text on 404', async () => {
    mockApi({});
    render(ArtistPage);
    expect(await screen.findByText('Nothing found for Daft Punk.')).toBeInTheDocument();
  });

  it('says so when the page cannot be loaded', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
    render(ArtistPage);
    expect(await screen.findByText('Could not load this page. Please try again.')).toBeInTheDocument();
  });
});

describe('a shared ArtistPage', () => {
  it('sends the narrowed range', async () => {
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    const { calls } = await show({}, 't');
    expect(calls).toHaveLength(5);
    for (const call of calls) {
      expect(call).toContain('start=2026-11-01');
      expect(call).toContain('end=2026-12-01');
    }
  });

  it("shows the owner's local date", async () => {
    const late = '2024-11-08T00:30:00+01:00';
    await show({ artist: detail('Daft Punk', { first_listen: late, last_listen: late }) }, 'tok');
    expect(screen.getByText('first heard 8 Nov 2024 · last heard 8 Nov 2024')).toBeInTheDocument();
  });

  it('reads from the shared endpoints and links under the share', async () => {
    const { calls } = await show({}, 'tok');
    expect(calls.length).toBeGreaterThan(0);
    expect(calls.every((c) => c.startsWith('/shared/tok/'))).toBe(true);
    const inPage = screen.getAllByRole('link').map((a) => a.getAttribute('href')!).filter((h) => h.startsWith('/'));
    expect(inPage).toContain('/s/tok/album?artist=Daft+Punk&album=Discovery');
    expect(inPage.every((href) => href.startsWith('/s/tok/'))).toBe(true);
  });

  it('never shows the numbers of one share under another', async () => {
    const { release } = stubDeferredFetch(
      (u) => {
        const [, , token, path] = u.pathname.split('/');
        return bodies({ artist: detail('Daft Punk', { listens: token === 'one' ? 111 : 222 }) })[
          path as keyof ReturnType<typeof bodies>
        ];
      },
      (u) => u.pathname.startsWith('/shared/two/')
    );
    const { rerender } = render(ArtistPage, { token: 'one' });
    expect(await screen.findByText('111 plays')).toBeInTheDocument();
    await rerender({ token: 'two' });
    await settle();
    expect(screen.queryByText('111 plays')).toBeNull();
    expect(screen.queryByRole('heading', { level: 1 })).toBeNull();
    release();
    expect(await screen.findByText('222 plays')).toBeInTheDocument();
  });
});

describe('a message about one share', () => {
  it.each([
    ['Nothing found for Daft Punk.', 404], ['Could not load this page. Please try again.', 500]
  ])('"%s" does not stand under the next one', async (message, status) => {
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL) => {
      const [, , token, path] = new URL(String(input), 'http://localhost').pathname.split('/');
      if (token === 'one') return Response.json({ detail: 'no' }, { status });
      await gate;
      return Response.json(bodies()[path as keyof ReturnType<typeof bodies>]);
    }));
    const { rerender } = render(ArtistPage, { token: 'one' });
    expect(await screen.findByText(message)).toBeInTheDocument();
    await rerender({ token: 'two' });
    await settle();
    expect(screen.queryByText(message)).toBeNull();
    release();
    await waitFor(() => expect(heading()).toHaveTextContent('Daft Punk'));
  });
});

describe('ArtistPage across a change', () => {
  const answer = (u: URL) => {
    const name = u.searchParams.get('artist') ?? '';
    const listens = u.searchParams.get('start') === '2026-09-01' ? 111 : 222;
    return bodies({ artist: detail(name, { listens }) })[
      u.pathname.replace('/stats/', '') as keyof ReturnType<typeof bodies>
    ];
  };

  it('replaces the numbers with a message when a new range fails, and recovers', async () => {
    const { calls } = await show();
    const working = globalThis.fetch;
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
    range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
    expect(await screen.findByText('Could not load this page. Please try again.')).toBeInTheDocument();
    expect(screen.queryByRole('heading')).toBeNull();
    vi.stubGlobal('fetch', working);
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    await waitFor(() => expect(heading()).toBeInTheDocument());
    expect(screen.queryByText(/^Could not load/)).toBeNull();
    expect(calls).toHaveLength(10);
  });

  it('loads the new item when the URL changes', async () => {
    const { calls } = await show();
    setUrl(url('Other'));
    await waitFor(() =>
      expect(calls.some((c) => c.startsWith('/stats/artist?') && c.includes('artist=Other'))).toBe(true)
    );
  });

  it('ignores a slow response for the previous URL', async () => {
    const { release } = stubDeferredFetch(answer, (u) => u.searchParams.get('artist') === 'Slow');
    setUrl(url('Slow'));
    render(ArtistPage);
    await settle();
    setUrl(url('Fast'));
    await waitFor(() => expect(heading()).toHaveTextContent('Fast'));
    release();
    await settle();
    expect(heading()).toHaveTextContent('Fast');
  });

  it('marks the old artist as loading until the new one is there', async () => {
    const { release } = stubDeferredFetch(answer, (u) => u.searchParams.get('artist') === 'Slow');
    const { container } = render(ArtistPage);
    await waitFor(() => expect(heading()).toHaveTextContent('Daft Punk'));
    await act(() => setUrl(url('Slow')));
    expect(heading()).toHaveTextContent('Daft Punk');
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'true');
    release();
    await waitFor(() => expect(heading()).toHaveTextContent('Slow'));
    expect(container.querySelector('.page-head')).toHaveAttribute('aria-busy', 'false');
  });

  it('names the artist that was not found while the next one loads', async () => {
    const { release } = stubDeferredFetch(
      (u) => (u.searchParams.get('artist') === 'Gone' ? undefined : answer(u)),
      (u) => u.searchParams.get('artist') === 'Slow'
    );
    setUrl(url('Gone'));
    render(ArtistPage);
    await screen.findByText('Nothing found for Gone.');
    await act(() => setUrl(url('Slow')));
    expect(screen.getByText('Nothing found for Gone.')).toBeInTheDocument();
    release();
    await waitFor(() => expect(heading()).toHaveTextContent('Slow'));
  });

  it('keeps numbers, ridge and eyebrow of the old range until the new one is there', async () => {
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const { release } = stubDeferredFetch(answer, (u) => u.searchParams.get('start') === '2026-10-01');
    const { container } = render(ArtistPage);
    const one = (selector: string) => container.querySelector(selector);
    await screen.findByText('111 plays');
    range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
    await act(() => loadHistoryOf('2024-06-10'));
    await act(() => selectedSpan.set({ span: { from: '2026-10-01', to: '2026-10-31' }, today: TODAY }));
    expect(one('.page-head')).toHaveAttribute('aria-busy', 'true');
    expect(screen.getByText('111 plays')).toBeInTheDocument();
    expect(one('.eyebrow')).toHaveTextContent('artist · sep 1 – sep 30');
    expect(vertices(one('path.front'))).toBe(30);
    release();
    await screen.findByText('222 plays');
    expect(one('.page-head')).toHaveAttribute('aria-busy', 'false');
    expect(one('.eyebrow')).toHaveTextContent('artist · oct 1 – oct 31');
    expect(vertices(one('path.front'))).toBe(31);
  });

  function loadHistoryOf(from: string) {
    const fetchPage = globalThis.fetch;
    const days = [from, TODAY].map((d) => ({ period: `${d}T00:00:00`, count: 3 }));
    vi.stubGlobal('fetch', vi.fn(async () => Response.json(days)));
    const loaded = loadHistory(undefined, { last: TODAY });
    vi.stubGlobal('fetch', fetchPage);
    return loaded;
  }

  it.each([
    ['the clock moves on within the day', () => {
      vi.setSystemTime(new Date(NOW.getTime() + 5 * 60_000));
      refreshNow();
    }],
    ['the history arrives', () => loadHistoryOf('2024-06-10')],
    ['the selected span is published', () => selectedSpan.set({ span: lastDays(30, TODAY), today: TODAY })]
  ])('does not load again when %s', async (_, change) => {
    const { calls } = await show();
    expect(calls).toHaveLength(5);
    await act(change);
    await settle();
    expect(calls).toHaveLength(5);
  });
});
