import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, it, expect, vi } from 'vitest';

const pageState = vi.hoisted(() => ({ url: new URL('http://localhost/history') }));
vi.mock('$app/state', () => ({ page: pageState }));

import HistoryPage from './HistoryPage.svelte';
import { auth } from '#lib/stores/auth.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';

const row = (id: number, played_at: string, overrides: Record<string, unknown> = {}) => ({
  id,
  track: `Track ${id}`,
  artist: 'Daft Punk',
  album: 'Discovery',
  played_at,
  duration_sec: 180,
  source: 'lastfm',
  image_url: null,
  ...overrides
});

describe('HistoryPage', () => {
  beforeEach(() => {
    pageState.url = new URL('http://localhost/history');
    auth.set({
      user: {
        username: 'paul',
        is_admin: false,
        timezone: 'UTC',
        disconnected: false,
        last_synced_at: null,
        last_played_at: null
      },
      loading: false
    });
  });

  it('groups listens into sessions and highlights a targeted session from URL params', async () => {
    pageState.url = new URL(
      'http://localhost/history?date=2026-10-05&session=2026-10-05T10:00:00Z'
    );
    const seen = stubFetch((_, url) => {
      if (url.startsWith('/stats/recent')) {
        return Response.json([
          row(3, '2026-10-05T14:00:00Z', { track: 'Later Song', source: 'spotify' }),
          row(2, '2026-10-05T10:10:00Z', { track: 'Harder Better' }),
          row(1, '2026-10-05T10:00:00Z', { track: 'One More Time' })
        ]);
      }
    });

    const { container } = render(HistoryPage);
    await screen.findByText('One More Time');
    expect(seen.some((u) => u.includes('start=2026-10-05') && u.includes('end=2026-10-06'))).toBe(true);
    expect(container.querySelector('.source')).toHaveTextContent('Spotify');
    const sessions = container.querySelectorAll('section.session');
    expect(sessions).toHaveLength(2);
    expect(sessions[0]).not.toHaveAttribute('data-session-target');
    expect(sessions[1]).toHaveAttribute('data-session-target', 'true');
  });

  it('paginates with cursor parameters on Load more', async () => {
    const firstPage = Array.from({ length: 50 }, (_, i) =>
      row(100 - i, new Date(Date.UTC(2026, 9, 5, 12, 0) - i * 60_000).toISOString())
    );
    const secondPage = [row(50, '2026-10-05T10:00:00Z', { track: 'Older Track' })];
    const seen = stubFetch((_, url) => {
      if (!url.startsWith('/stats/recent')) return;
      return Response.json(url.includes('before_id=51') ? secondPage : firstPage);
    });

    render(HistoryPage);
    const btn = await screen.findByRole('button', { name: 'Load more' });
    await userEvent.click(btn);
    await screen.findByText('Older Track');
    expect(seen.some((u) => u.includes('before_id=51') && u.includes('before_played_at='))).toBe(true);
    expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
  });

  it('filters by source and search query and works in shared mode', async () => {
    const seen = stubFetch((_, url) => {
      if (url.startsWith('/shared/TOK/recent')) {
        return Response.json([row(1, '2026-10-05T10:00:00Z', { track: 'Aerodynamic' })]);
      }
    });

    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Aerodynamic');
    await userEvent.selectOptions(screen.getByLabelText('Source'), 'spotify');
    await waitFor(() =>
      expect(seen.some((u) => u.startsWith('GET /shared/TOK/recent') && u.includes('source=spotify'))).toBe(true)
    );
  });

  it('offers listens from scrobblers as a source', async () => {
    const seen = stubFetch((_, url) => {
      if (url.startsWith('/shared/TOK/recent')) {
        return Response.json([row(1, '2026-12-05T10:00:00Z', { track: 'Glass Hour', source: 'scrobble' })]);
      }
    });

    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Glass Hour');
    await userEvent.selectOptions(screen.getByLabelText('Source'), 'Scrobbler');
    await waitFor(() =>
      expect(seen.some((u) => u.includes('source=scrobble'))).toBe(true)
    );
  });
});
