import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import Dashboard from './Dashboard.svelte';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';
import { auth } from '#lib/stores/auth.ts';
import { range } from '#lib/stores/range.ts';

describe('Dashboard across a range change', () => {
  const SEPTEMBER = { kind: 'custom', from: '2026-09-01', to: '2026-09-30' } as const;
  const OCTOBER = { kind: 'custom', from: '2026-10-01', to: '2026-10-31' } as const;
  const ME = { username: 'p', is_admin: false, timezone: 'UTC' };
  const isSeptember = (u: URL) => u.searchParams.get('start') === '2026-09-01';
  const settle = () => new Promise((r) => setTimeout(r, 50));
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
      '/stats/clock': new Array(24).fill(0),
      '/stats/weekday': new Array(7).fill(0),
      '/stats/recent': [],
      '/stats/sources': {
        imported: old ? 11 : 22, imported_before_live: 0, first_live: null,
        sources: [{ source: 'spotify', listens: 33 }]
      }
    };
    return bodies[u.pathname];
  }

  beforeEach(() => {
    auth.set({ user: ME as never, loading: false });
    range.set(SEPTEMBER);
  });
  afterEach(() => range.set({ kind: 'rolling', key: '30d' }));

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

  it('takes the old import note away with the old numbers', async () => {
    const { release } = stubDeferredFetch(
      answer, (u) => !isSeptember(u) && u.pathname === '/stats/sources'
    );
    render(Dashboard);
    await screen.findByText(/^11 of these listens/);
    range.set(OCTOBER);
    await screen.findByText('222');
    expect(screen.queryByText(/of these listens/)).toBeNull();
    release();
    expect(await screen.findByText(/^22 of these listens/)).toBeInTheDocument();
  });

  it('asks once, with the bucket of the new range, after a bucket was picked', async () => {
    const { calls } = mockApi({
      '/stats/summary': { total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 60 },
      '/stats/metrics-over-time': [], '/stats/top-artists': [], '/stats/top-tracks': [],
      '/stats/top-albums': [], '/stats/clock': new Array(24).fill(0),
      '/stats/weekday': new Array(7).fill(0), '/stats/recent': []
    });
    render(Dashboard);
    await screen.findByText('42');
    await userEvent.selectOptions(screen.getAllByLabelText('Bucket')[0], 'month');
    await waitFor(() => expect(calls.some((c) => c.includes('bucket=month'))).toBe(true));
    await settle();

    calls.length = 0;
    range.set(OCTOBER);
    await settle();
    const of = (path: string) => calls.filter((c) => c.startsWith(`/stats/${path}?`));
    expect(of('metrics-over-time')).toEqual([expect.stringContaining('bucket=day')]);
    expect(of('summary')).toHaveLength(1);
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
});

describe('Dashboard', () => {
  it('loads and renders the headline stats and top lists', async () => {
    mockApi({
      '/stats/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
      },
      // Empty trend → charts show no y-axis numbers, so the stat-card values below stay unique.
      '/stats/metrics-over-time': [],
      '/stats/top-artists': [{ artist: 'Daft Punk', count: 10, image_url: null }],
      '/stats/top-tracks': [{ track: 'Aerodynamic', artist: 'Daft Punk', count: 6 }],
      '/stats/top-albums': [{ album: 'Discovery', artist: 'Daft Punk', count: 8, image_url: null }],
      '/stats/clock': new Array(24).fill(0),
      '/stats/weekday': new Array(7).fill(0),
      '/stats/recent': []
    });

    render(Dashboard);
    await waitFor(() => expect(screen.getByText('42')).toBeInTheDocument());
    expect(screen.getByText('Daft Punk')).toBeInTheDocument();
    expect(screen.getByText('Aerodynamic — Daft Punk')).toBeInTheDocument();
    expect(screen.getByText('2h 0m')).toBeInTheDocument(); // 7200s formatted
  });

  const rest = {
    '/stats/metrics-over-time': [],
    '/stats/top-artists': [],
    '/stats/top-tracks': [],
    '/stats/top-albums': [],
    '/stats/clock': new Array(24).fill(0),
    '/stats/weekday': new Array(7).fill(0),
    '/stats/recent': []
  };

  it('says how many listens in range have no known length', async () => {
    mockApi({
      ...rest,
      '/stats/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8,
        total_seconds: 7200, unknown_duration_listens: 12
      }
    });
    render(Dashboard);
    await waitFor(() => expect(screen.getByText('12 without a known length')).toBeInTheDocument());
  });

  it('shows the change against the previous period on each card', async () => {
    mockApi({
      ...rest,
      '/stats/summary': {
        total_listens: 112, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 3600,
        previous: {
          total_listens: 100, distinct_artists: 10, distinct_tracks: 30, distinct_albums: 8, total_seconds: 0
        }
      }
    });
    render(Dashboard);
    await waitFor(() => expect(screen.getByText('+12 % vs. previous')).toBeInTheDocument());
    expect(screen.getByText('−50 % vs. previous')).toBeInTheDocument();
    expect(screen.getByText('±0 % vs. previous')).toBeInTheDocument();
    // previous seconds is 0, so no delta there: exactly three deltas
    expect(screen.getAllByText(/vs\. previous/)).toHaveLength(3);
  });

  it('shows no change without previous data', async () => {
    mockApi({
      ...rest,
      '/stats/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200,
        previous: null
      }
    });
    render(Dashboard);
    await waitFor(() => expect(screen.getByText('42')).toBeInTheDocument());
    expect(screen.queryByText(/vs\. previous/)).toBeNull();
  });

  it('shows no change in shared mode', async () => {
    mockApi({
      ...rest,
      '/shared/tok/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200,
        previous: {
          total_listens: 21, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
        }
      },
      '/shared/tok/metrics-over-time': [],
      '/shared/tok/top-artists': [],
      '/shared/tok/top-tracks': [],
      '/shared/tok/top-albums': [],
      '/shared/tok/clock': new Array(24).fill(0),
      '/shared/tok/weekday': new Array(7).fill(0),
      '/shared/tok/recent': []
    });
    render(Dashboard, { token: 'tok' });
    await waitFor(() => expect(screen.getByText('42')).toBeInTheDocument());
    expect(screen.queryByText(/vs\. previous/)).toBeNull();
  });

  it('links top-list rows under the share base in shared mode', async () => {
    mockApi({
      ...rest,
      '/shared/tok/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
      },
      '/shared/tok/metrics-over-time': [],
      '/shared/tok/top-artists': [{ artist: 'Daft Punk', count: 10, image_url: null }],
      '/shared/tok/top-tracks': [],
      '/shared/tok/top-albums': [{ album: null, artist: 'Daft Punk', count: 2, image_url: null }],
      '/shared/tok/clock': new Array(24).fill(0),
      '/shared/tok/weekday': new Array(7).fill(0),
      '/shared/tok/recent': []
    });
    render(Dashboard, { token: 'tok' });
    const link = await screen.findByRole('link', { name: 'Daft Punk' });
    expect(link.getAttribute('href')!.startsWith('/s/tok/artist?')).toBe(true);
    expect(screen.getByText('Unknown album — Daft Punk').closest('a')).toHaveAttribute(
      'href', '/s/tok/artist?artist=Daft+Punk');
  });

  it("labels the clock with the user's timezone, and with local time in share mode", async () => {
    auth.set({
      user: { username: 'p', is_admin: false, timezone: 'Europe/Berlin', tidal_user_id: '1' },
      loading: false
    });
    const summary = { total_listens: 1, distinct_artists: 1, distinct_tracks: 1, distinct_albums: 1, total_seconds: 60 };
    mockApi({ ...rest, '/stats/summary': summary, '/shared/tok/summary': summary,
      '/shared/tok/metrics-over-time': [], '/shared/tok/top-artists': [], '/shared/tok/top-tracks': [],
      '/shared/tok/top-albums': [], '/shared/tok/clock': new Array(24).fill(0),
      '/shared/tok/weekday': new Array(7).fill(0), '/shared/tok/recent': [] });
    const own = render(Dashboard);
    await waitFor(() => expect(screen.getByText('By hour (Europe/Berlin)')).toBeInTheDocument());
    own.unmount();
    render(Dashboard, { token: 'tok' });
    await waitFor(() => expect(screen.getByText('By hour (local time)')).toBeInTheDocument());
  });

  it('shows what is playing on the own overview', async () => {
    const { calls } = mockApi({
      ...rest,
      '/stats/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
      },
      '/stats/now-playing': { track: 'Nightcall', artist: 'Kavinsky', album: 'OutRun', image_url: null }
    });
    render(Dashboard);
    expect(await screen.findByText('now playing')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Nightcall' })).toBeInTheDocument();
    expect(calls).toContain('/stats/now-playing');
  });

  it('shows now playing in a share view when the share enables it', async () => {
    const shared = Object.fromEntries(
      Object.entries(rest).map(([path, body]) => [path.replace('/stats/', '/shared/TOK/'), body])
    );
    const { calls } = mockApi({
      ...shared,
      '/shared/TOK/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
      },
      '/shared/TOK/now-playing': { track: 'Nightcall', artist: 'Kavinsky', album: 'OutRun', image_url: null }
    });
    render(Dashboard, { props: { token: 'TOK' } });
    expect(await screen.findByText('now playing')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Nightcall' })).toHaveAttribute(
      'href', '/s/TOK/track?artist=Kavinsky&track=Nightcall'
    );
    expect(calls).toContain('/shared/TOK/now-playing');
  });

  it('hides now playing in a share view when the share returns null', async () => {
    const shared = Object.fromEntries(
      Object.entries(rest).map(([path, body]) => [path.replace('/stats/', '/shared/TOK/'), body])
    );
    mockApi({
      ...shared,
      '/shared/TOK/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
      },
      '/shared/TOK/now-playing': null
    });
    render(Dashboard, { props: { token: 'TOK' } });
    await waitFor(() => expect(screen.getByText('42')).toBeInTheDocument());
    expect(screen.queryByText('now playing')).toBeNull();
  });

  it('notes how many listens before the first live listen come from an import', async () => {
    auth.set({ user: { username: 'paul', is_admin: false, timezone: 'UTC' } as never, loading: false });
    mockApi({
      ...rest,
      '/stats/summary': { total_listens: 20000, distinct_artists: 1, distinct_tracks: 1, distinct_albums: 1, total_seconds: 0 },
      '/stats/sources': {
        imported: 9000, imported_before_live: 8714, first_live: '2021-07-01T08:00:00+00:00',
        sources: [{ source: 'spotify', listens: 9000 }]
      }
    });
    render(Dashboard);
    expect(await screen.findByText(/8,714 listens before 1 Jul 2021 come from a Spotify import/))
      .toBeInTheDocument();
  });

  it('says nothing about imports when there are none', async () => {
    mockApi({
      ...rest,
      '/stats/summary': { total_listens: 3, distinct_artists: 1, distinct_tracks: 1, distinct_albums: 1, total_seconds: 0 },
      '/stats/sources': { imported: 0, imported_before_live: 0, first_live: null, sources: [] }
    });
    render(Dashboard);
    await waitFor(() => expect(screen.getByText('3')).toBeInTheDocument());
    expect(screen.queryByText(/import/)).toBeNull();
  });

  it('lets the user switch trend bucket manually and links Recent to /history', async () => {
    const { calls } = mockApi({
      ...rest,
      '/stats/summary': {
        total_listens: 42, distinct_artists: 5, distinct_tracks: 30, distinct_albums: 8, total_seconds: 7200
      }
    });
    render(Dashboard);
    await waitFor(() => expect(screen.getByText('42')).toBeInTheDocument());
    const selects = screen.getAllByLabelText('Bucket');
    expect(selects.length).toBe(3);
    const historyLink = screen.getAllByRole('link', { name: 'View all →' }).find(
      (a) => a.getAttribute('href') === '/history'
    );
    expect(historyLink).toBeTruthy();
    await (await import('@testing-library/user-event')).default.selectOptions(selects[0], 'month');
    await waitFor(() =>
      expect(calls.some((c) => c.includes('/stats/metrics-over-time') && c.includes('bucket=month'))).toBe(true)
    );
  });
});
