import { render, screen, waitFor, within } from '@testing-library/svelte';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { setUrl } from '#lib/test/pageState.ts';
import { mockApi } from '#lib/test/mockApi.ts';
import { range } from '#lib/stores/range.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';

vi.mock('$app/state', () => import('#lib/test/pageState.ts'));

import GenrePage from './GenrePage.svelte';

const routes = (prefix: string) => ({
  [`${prefix}/genre`]: { genre: 'french house', listens: 1234, seconds: 7200, artists: 2 },
  [`${prefix}/metrics-over-time`]: [],
  [`${prefix}/top-artists`]: [
    { artist: 'Daft Punk', count: 900, image_url: null },
    { artist: 'Justice', count: 334, image_url: null }
  ]
});
const heading = () => screen.getByRole('heading', { level: 1 });

describe('GenrePage', () => {
  beforeEach(() => {
    range.set({ kind: 'rolling', key: '30d' });
    setUrl(new URL('http://localhost/genre?genre=french+house'));
  });
  afterEach(() => {
    sharedRange.set(null);
    sharedScope.set(null);
  });

  it('a shared view sends the narrowed range', async () => {
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    const { calls } = mockApi(routes('/shared/t'));
    render(GenrePage, { token: 't' });
    await waitFor(() => expect(calls).toHaveLength(3));
    for (const call of calls) {
      expect(call).toContain('start=2026-11-01');
      expect(call).toContain('end=2026-12-01');
    }
  });

  it('shows the totals and the top artists of the genre', async () => {
    mockApi(routes('/stats'));
    render(GenrePage);
    await waitFor(() => expect(heading()).toHaveTextContent('french house'));
    expect(screen.getByText('1,234')).toBeInTheDocument();
    expect(screen.getByText('2h 0m')).toBeInTheDocument();
    const list = within(screen.getByRole('heading', { name: 'Top Artists' }).closest('section')!);
    expect(list.getByRole('link', { name: 'Daft Punk' })).toHaveAttribute('href', '/artist?artist=Daft+Punk');
    expect(list.getByText('Justice')).toBeInTheDocument();
    expect(screen.getByText('Listens over time').closest('figure')).toBeInTheDocument();
  });

  it('says how many listens have no known length', async () => {
    mockApi({
      ...routes('/stats'),
      '/stats/genre': {
        genre: 'french house', listens: 1234, seconds: 7200, artists: 2, unknown_duration_listens: 9
      }
    });
    render(GenrePage);
    expect(await screen.findByText('9 without a known length')).toBeInTheDocument();
  });

  it('asks every endpoint for the genre inside the selected range', async () => {
    const { calls } = mockApi(routes('/stats'));
    render(GenrePage);
    await waitFor(() => expect(calls).toHaveLength(3));
    for (const path of ['genre', 'metrics-over-time', 'top-artists']) {
      const call = calls.find((c) => c.startsWith(`/stats/${path}?`))!;
      expect(call).toContain('genre=french+house');
      expect(call).toContain('start=');
    }
  });

  it('reads the shared endpoints and links inside the share', async () => {
    const { calls } = mockApi(routes('/shared/tok'));
    render(GenrePage, { token: 'tok' });
    await waitFor(() => expect(heading()).toHaveTextContent('french house'));
    expect(calls.every((c) => c.startsWith('/shared/tok/') && !c.includes('start='))).toBe(true);
    expect(screen.getByRole('link', { name: 'Daft Punk' }))
      .toHaveAttribute('href', '/s/tok/artist?artist=Daft+Punk');
  });

  it('says so when nothing carries the genre', async () => {
    mockApi({});
    render(GenrePage);
    await waitFor(() => expect(screen.getByText('Nothing found for french house.')).toBeInTheDocument());
  });
});
