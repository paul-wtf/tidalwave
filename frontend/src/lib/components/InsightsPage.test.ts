import { render, screen, waitFor } from '@testing-library/svelte';
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { mockApi } from '#lib/test/mockApi.ts';
import { auth } from '#lib/stores/auth.ts';
import { range } from '#lib/stores/range.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import InsightsPage from './InsightsPage.svelte';

const routes = (prefix: string) => ({
  [`${prefix}/on-this-day`]: [
    { year: 2025, listens: 3, top_tracks: [{ track: 'Aerodynamic', artist: 'Daft Punk', count: 3 }] }
  ],
  [`${prefix}/records`]: {
    longest_streak: null, current_streak: null,
    busiest_day: { date: '2026-10-05', listens: 8 }, longest_session: null
  },
  [`${prefix}/heatmap`]: { start: '2026-11-01', end: '2026-11-03', days: [{ date: '2026-11-02', listens: 2 }] },
  [`${prefix}/milestones`]: {
    total: 1200,
    reached: [{ count: 1000, played_at: '2026-01-05T10:00:00+00:00', track: 'Nightcall', artist: 'Kavinsky', album: null }],
    next: { count: 5000, remaining: 3800 }
  },
  [`${prefix}/hour-weekday`]: Array.from({ length: 7 }, () => new Array(24).fill(1)),
  [`${prefix}/genres`]: {
    genres: [{ genre: 'synthwave', listens: 40, artists: 3 }], artists: 3, tagged_artists: 3
  },
  [`${prefix}/decades`]: { decades: [{ decade: 2010, listens: 40 }], known: 40, unknown: 0, pending: 0 },
  [`${prefix}/album-runs`]: { total: 0, runs: [] },
  [`${prefix}/taste-evolution`]: {
    bucket: 'month',
    genres: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: 'synthwave', values: [10, 20] }] },
    decades: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: '2010s', values: [10, 20] }] }
  },
  [`${prefix}/habits`]: {
    session_count: 4,
    avg_session_minutes: 28.5,
    avg_session_tracks: 7.2,
    top_openers: [{ track: 'Nightcall', artist: 'Kavinsky', count: 3 }],
    repeat_streaks: [{ track: 'Nightcall', artist: 'Kavinsky', count: 4, started_at: '2026-10-05T10:00:00Z' }],
    monthly_discovery: [{ month: '2026-10', new_listens: 5, total_listens: 20, rate: 0.25 }]
  },
  [`${prefix}/discoveries`]: {
    new_artists: [], new_tracks_count: 0, new_tracks: [], rediscoveries: []
  }
});
const headings = () => screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);

describe('InsightsPage', () => {
  beforeEach(() => range.set({ kind: 'rolling', key: '30d' }));
  afterEach(() => {
    sharedRange.set(null);
    sharedScope.set(null);
  });

  it('shows the sections in order', async () => {
    mockApi(routes('/stats'));
    render(InsightsPage);
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Discoveries' })).toBeInTheDocument());
    expect(headings()).toEqual([
      'On this day', 'Streaks and records', 'Listening heatmap',
      'By weekday and hour (UTC)', 'Genres', 'By decade', 'Taste over time',
      'Listening habits', 'Albums played through', 'Discoveries'
    ]);
    const milestones = screen.getByRole('heading', { name: 'Milestones', level: 3 });
    const heatmap = screen.getByRole('heading', { name: 'Listening heatmap' });
    expect(milestones.compareDocumentPosition(heatmap)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(screen.getByRole('img', { name: 'Listens by release decade' })).toBeInTheDocument();
  });

  it('sends the selected range to range-bound endpoints but not to on-this-day or milestones', async () => {
    const { calls } = mockApi(routes('/stats'));
    render(InsightsPage);
    await waitFor(() => expect(calls.length).toBe(11));
    expect(calls.find((c) => c.startsWith('/stats/on-this-day'))).toBe('/stats/on-this-day');
    expect(calls.find((c) => c.startsWith('/stats/milestones'))).toBe('/stats/milestones');
    for (const p of ['records', 'heatmap', 'hour-weekday', 'discoveries', 'genres', 'decades', 'album-runs', 'taste-evolution', 'habits']) {
      expect(calls.find((c) => c.startsWith(`/stats/${p}?`))).toContain('start=');
    }
  });

  it('uses the dashboard container', async () => {
    mockApi(routes('/stats'));
    const { container } = render(InsightsPage);
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Discoveries' })).toBeInTheDocument());
    expect(container.querySelector('.dashboard')).not.toBeNull();
  });

  it('asks for a range instead of discoveries and skips the request for all time', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    const { calls } = mockApi(routes('/stats'));
    render(InsightsPage);
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Listening heatmap' })).toBeInTheDocument());
    expect(screen.getByRole('heading', { name: 'Discoveries' })).toBeInTheDocument();
    expect(screen.getByText('Pick a range to see discoveries.')).toBeInTheDocument();
    expect(calls.some((c) => c.includes('discoveries'))).toBe(false);
  });

  it('reads the shared endpoints without range params in share mode', async () => {
    const { calls } = mockApi(routes('/shared/tok'));
    render(InsightsPage, { token: 'tok' });
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Discoveries' })).toBeInTheDocument());
    expect(calls.sort()).toEqual([
      '/shared/tok/album-runs?limit=10', '/shared/tok/decades', '/shared/tok/discoveries',
      '/shared/tok/genres?limit=10', '/shared/tok/habits', '/shared/tok/heatmap',
      '/shared/tok/hour-weekday', '/shared/tok/on-this-day', '/shared/tok/records',
      '/shared/tok/taste-evolution?bucket=month'
    ]);
    expect(screen.queryByRole('heading', { name: 'Milestones' })).toBeNull();
    expect(screen.getByRole('link', { name: 'synthwave' })).toHaveAttribute('href', '/s/tok/genre?genre=synthwave');
  });

  it('follows the narrowed range of a share and asks nothing new when its scope arrives', async () => {
    const { calls } = mockApi(routes('/shared/tok'));
    render(InsightsPage, { token: 'tok' });
    await waitFor(() => expect(calls).toHaveLength(10));
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
    await new Promise((r) => setTimeout(r, 20));
    expect(calls).toHaveLength(10);
    calls.length = 0;
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    await waitFor(() => expect(calls).toHaveLength(10));
    expect(calls.filter((c) => !c.includes('start=2026-11-01&end=2026-12-01'))).toEqual(
      ['/shared/tok/on-this-day']
    );
    expect(calls).toContain('/shared/tok/taste-evolution?bucket=month&start=2026-11-01&end=2026-12-01');
  });

  it('asks nothing new over all time when the history arrives and moves the bucket', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    clearHistory();
    const { calls } = mockApi({
      ...routes('/stats'),
      '/stats/history': [{ period: '2026-11-01T00:00:00', count: 1 }]
    });
    render(InsightsPage);
    await waitFor(() => expect(calls).toHaveLength(10));
    await loadHistory(undefined, { last: '2026-12-25' });
    await new Promise((r) => setTimeout(r, 20));
    expect(calls.filter((c) => !c.startsWith('/stats/history'))).toHaveLength(10);
    clearHistory();
  });

  it('asks again over all time after a timezone change', async () => {
    const me = (timezone: string) => ({
      user: { username: 'p', is_admin: false, timezone, tidal_user_id: '1' }, loading: false
    });
    auth.set(me('UTC'));
    range.set({ kind: 'rolling', key: 'all' });
    const { calls } = mockApi(routes('/stats'));
    render(InsightsPage);
    await waitFor(() => expect(calls).toHaveLength(10));
    auth.set(me('Europe/Berlin'));
    await waitFor(() => expect(calls).toHaveLength(20));
    auth.set({ user: null, loading: true });
  });

  it('asks again when an open share on screen moves on to another day', async () => {
    const to = (day: string) => ({ span: { from: '2026-11-01', to: day }, tz: 'UTC' });
    const { calls } = mockApi(routes('/shared/tok'));
    render(InsightsPage, { token: 'tok' });
    await waitFor(() => expect(calls).toHaveLength(10));
    sharedScope.set(to('2026-12-25'));
    sharedScope.set(to('2026-12-26'));
    await waitFor(() => expect(calls).toHaveLength(20));
  });

  it('shows an error message when a request fails', async () => {
    mockApi({});
    render(InsightsPage);
    await waitFor(() => expect(screen.getByText('Could not load this page. Please try again.')).toBeInTheDocument());
  });
});
