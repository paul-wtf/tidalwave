import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { SvelteURL } from 'svelte/reactivity';
import { get } from 'svelte/store';
import { afterEach, beforeEach, describe, it, expect, vi } from 'vitest';

const pageState = vi.hoisted(() => ({ url: new URL('http://localhost/history') }));
vi.mock('$app/state', () => ({ page: pageState }));
const goto = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ goto }));

import HistoryPage from './HistoryPage.svelte';
import { auth } from '#lib/stores/auth.ts';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { moveScope, sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';
import { titleHeads } from '#lib/test/titleHeads.ts';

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
    goto.mockClear();
    pageState.url = new URL('http://localhost/history');
    auth.set({
      user: {
        username: 'paul',
        is_admin: false,
        timezone: 'UTC',
        tidal_user_id: '1'
      },
      loading: false
    });
  });
  afterEach(() => {
    range.set({ kind: 'rolling', key: '30d' });
    sharedRange.set(null);
    sharedScope.set(null);
  });

  it('opens with a title head', () => {
    stubFetch((_, url) => (url.startsWith('/stats/recent') ? Response.json([]) : undefined));
    const { container } = render(HistoryPage);
    expect(titleHeads(container)).toEqual([{ eyebrow: 'history', title: 'Listening history' }]);
  });

  it.each([
    ['signed in', undefined, '/history', '/stats/recent?limit=50'],
    ['in a share', 'TOK', '/s/TOK/history', '/shared/TOK/recent?limit=50']
  ])('names the artist, album and track of its address and clears them %s', async (_, token, path, api) => {
    range.set({ kind: 'rolling', key: 'all' });
    const query = 'artist=Daft+Punk&album=Discovery&track=Aerodynamic';
    pageState.url = new URL(`http://localhost${path}?${query}&source=spotify`);
    const seen = stubFetch((_, url) =>
      url.startsWith(api) ? Response.json([row(1, '2026-10-05T10:00:00Z', { artist: 'Air' })]) : undefined
    );
    render(HistoryPage, { token });
    await screen.findByText('Track 1');
    const filters = screen.getByRole('region', { name: 'History filters' });
    for (const text of [/^Artist\s*Daft Punk$/, /^Album\s*Discovery$/, /^Track\s*Aerodynamic$/]) {
      expect(within(filters).getByText((_, el) => el?.tagName === 'P' && text.test(el.textContent.trim())))
        .toBeInTheDocument();
    }

    await userEvent.click(within(filters).getByRole('button', { name: 'Clear filters' }));
    await settle();
    expect(seen).toEqual([`GET ${api}&${query}&source=spotify`, `GET ${api}`]);
    expect(goto).toHaveBeenCalledExactlyOnceWith(path, { replace: true, reset: false });
    expect(within(filters).queryByText('Daft Punk')).toBeNull();
    expect(within(filters).queryByRole('button', { name: 'Clear filters' })).toBeNull();
  });

  it('does not navigate to clear filters that are not in the address', async () => {
    stubFetch((_, url) => (url.startsWith('/stats/recent') ? Response.json([]) : undefined));
    render(HistoryPage);
    await userEvent.selectOptions(screen.getByLabelText('Source'), 'spotify');
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByLabelText<HTMLSelectElement>('Source').value).toBe('');
    expect(goto).not.toHaveBeenCalled();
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

  it('puts a space on both sides of the dash and the dot in the head of a session', async () => {
    stubFetch((_, url) => {
      if (url.startsWith('/stats/recent')) {
        return Response.json([
          row(2, '2026-10-05T10:10:00Z', { duration_sec: 240 }),
          row(1, '2026-10-05T10:00:00Z', { duration_sec: 240 })
        ]);
      }
    });
    const { container } = render(HistoryPage);
    await screen.findByText('2 listens', { exact: false });
    expect(container.querySelector('.session-head .span')!.textContent!.trim()).toMatch(/^\d\d:\d\d – \d\d:\d\d$/);
    expect(container.querySelector('.session-head .meta')!.textContent!.trim()).toMatch(/^2 listens · \S/);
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

  const page50 = (first: string) =>
    Array.from({ length: 50 }, (_, i) =>
      row(100 - i, new Date(Date.UTC(2026, 8, 30, 12, 0) - i * 60_000).toISOString(),
        i === 0 ? { track: first } : {})
    );
  const isSeptember = (u: URL) => u.searchParams.get('start') === '2026-09-01';
  const settle = () => new Promise((r) => setTimeout(r, 50));
  const toOctober = () => range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });

  it('drops a further page of a range it has left and starts paging anew', async () => {
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const { release } = stubDeferredFetch(
      (u) => {
        if (u.searchParams.has('before_id')) {
          return [row(1, '2026-09-01T10:00:00Z', { track: 'Older Track' })];
        }
        return page50(isSeptember(u) ? 'September Song' : 'October Song');
      },
      (u) => u.searchParams.has('before_id')
    );
    render(HistoryPage);
    await userEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    toOctober();
    await screen.findByText('October Song');
    expect(screen.getByRole('button', { name: 'Load more' })).toBeEnabled();
    release();
    await settle();
    expect(screen.queryByText('Older Track')).toBeNull();
  });

  it('offers no further page until the new range has answered', async () => {
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    stubDeferredFetch(
      (u) => page50(isSeptember(u) ? 'September Song' : 'October Song'),
      (u) => !isSeptember(u)
    );
    render(HistoryPage);
    await screen.findByRole('button', { name: 'Load more' });
    toOctober();
    await settle();
    expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
  });

  it('marks the old list as busy until the new range has answered', async () => {
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const { release } = stubDeferredFetch(
      (u) => page50(isSeptember(u) ? 'September Song' : 'October Song'),
      (u) => !isSeptember(u)
    );
    render(HistoryPage);
    const list = (await screen.findByText('September Song')).closest('.reloads');
    expect(list).toHaveAttribute('aria-busy', 'false');
    expect(list).not.toHaveClass('loading');
    toOctober();
    await waitFor(() => expect(list).toHaveAttribute('aria-busy', 'true'));
    expect(list).toHaveClass('loading');
    release();
    await screen.findByText('October Song');
    expect(list).toHaveAttribute('aria-busy', 'false');
    expect(list).not.toHaveClass('loading');
  });

  it('checks the sign-in when a further page is refused', async () => {
    const seen = stubFetch((_, url) => {
      if (url.includes('before_id') || url === '/auth/me') return new Response(null, { status: 401 });
      return Response.json(page50('Newest Song'));
    });
    render(HistoryPage);
    await userEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    await waitFor(() => expect(get(auth).user).toBeNull());
    expect(seen).toContain('GET /auth/me');
    expect(screen.queryByText(/^Could not load your listening history/)).toBeNull();
  });

  it('drops a search still being typed when the address changes', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    pageState.url = new SvelteURL('http://localhost/history');
    const seen = stubFetch(() => Response.json([row(1, '2026-10-05T10:00:00Z')]));
    render(HistoryPage);
    await screen.findByText('Track 1');
    const search = screen.getByLabelText<HTMLInputElement>('Filter listens');
    await userEvent.type(search, 'air');
    pageState.url.href = 'http://localhost/history?artist=Daft+Punk';
    await waitFor(() => expect(search.value).toBe(''));
    await new Promise((r) => setTimeout(r, 300));
    expect(seen).toEqual([
      'GET /stats/recent?limit=50', 'GET /stats/recent?limit=50&artist=Daft+Punk'
    ]);
  });

  it('ignores a late answer for the filtered list after clearing', async () => {
    pageState.url = new URL('http://localhost/history?artist=Daft+Punk');
    const { release } = stubDeferredFetch(
      (u) => [row(1, '2026-10-05T10:00:00Z', { track: u.searchParams.has('artist') ? 'Filtered Song' : 'Any Song' })],
      (u) => u.searchParams.has('artist')
    );
    render(HistoryPage);
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    await screen.findByText('Any Song');
    release();
    await settle();
    expect(screen.queryByText('Filtered Song')).toBeNull();
    expect(screen.getByText('Any Song')).toBeInTheDocument();
  });

  it('asks for further pages without the filter after clearing', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    pageState.url = new URL('http://localhost/history?artist=Daft+Punk');
    const seen = stubFetch((_, url) => {
      if (!url.startsWith('/stats/recent')) return;
      return Response.json(url.includes('before_id') ? [row(1, '2026-09-01T10:00:00Z')] : page50('Newest Song'));
    });
    render(HistoryPage);
    await screen.findByRole('button', { name: 'Load more' });
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    await screen.findByText('Track 1');
    expect(seen).toHaveLength(3);
    expect(seen[2]).toContain('before_id=51');
    expect(seen[2]).not.toContain('artist');
  });

  const dateField = () => screen.getByLabelText<HTMLInputElement>('Date');

  it('drops the date filter for a range picked after it, and keeps the source', async () => {
    pageState.url = new URL('http://localhost/history?date=2026-10-05&source=spotify');
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const seen = stubFetch((_, url) =>
      url.startsWith('/stats/recent') ? Response.json([row(1, '2026-10-05T10:00:00Z')]) : undefined
    );
    render(HistoryPage);
    await screen.findByText('Track 1');
    toOctober();
    await settle();
    expect(seen).toEqual([
      'GET /stats/recent?limit=50&start=2026-10-05&end=2026-10-06&source=spotify',
      'GET /stats/recent?limit=50&start=2026-10-01&end=2026-11-01&source=spotify'
    ]);
    expect(dateField().value).toBe('');
    expect(screen.getByLabelText<HTMLSelectElement>('Source').value).toBe('spotify');
  });

  it('drops the date filter for a range picked in a share, and keeps the search', async () => {
    pageState.url = new URL('http://localhost/s/TOK/history?date=2026-10-05&q=punk');
    const seen = stubFetch((_, url) =>
      url.startsWith('/shared/TOK/recent') ? Response.json([row(1, '2026-10-05T10:00:00Z')]) : undefined
    );
    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Track 1');
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    await settle();
    expect(seen).toEqual([
      'GET /shared/TOK/recent?limit=50&start=2026-10-05&end=2026-10-06&q=punk',
      'GET /shared/TOK/recent?limit=50&start=2026-11-01&end=2026-12-01&q=punk'
    ]);
    expect(dateField().value).toBe('');
    expect(screen.getByLabelText<HTMLInputElement>('Filter listens').value).toBe('punk');
  });

  it('drops the date filter when "all" is picked in a share that is not narrowed', async () => {
    pageState.url = new URL('http://localhost/s/TOK/history?date=2026-10-05');
    const seen = stubFetch((_, url) =>
      url.startsWith('/shared/TOK/recent') ? Response.json([row(1, '2026-10-05T10:00:00Z')]) : undefined
    );
    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Track 1');
    sharedRange.set(null);
    await settle();
    expect(seen).toEqual([
      'GET /shared/TOK/recent?limit=50&start=2026-10-05&end=2026-10-06',
      'GET /shared/TOK/recent?limit=50'
    ]);
    expect(dateField().value).toBe('');
  });

  it.each([
    ['cuts', '2026-12-20', '2026-12-26', { from: '2026-12-20', to: '2026-12-22' }],
    ['drops', '2026-12-23', '2026-12-29', null]
  ])('keeps the date when midnight %s the narrowed range of a share', async (_, from, to, left) => {
    pageState.url = new URL('http://localhost/s/TOK/history?date=2026-12-21');
    const seen = stubFetch((_, url) =>
      url.startsWith('/shared/TOK/recent') ? Response.json([row(1, '2026-12-21T10:00:00Z')]) : undefined
    );
    moveScope({ span: { from: '2026-12-19', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-12-19', to: '2026-12-22' });
    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Track 1');
    moveScope({ span: { from, to }, tz: 'UTC' });
    await settle();
    expect(get(sharedRange)).toEqual(left);
    expect(dateField().value).toBe('2026-12-21');
    expect(seen).toEqual(['GET /shared/TOK/recent?limit=50&start=2026-12-21&end=2026-12-22']);
  });

  it('drops the highlighted session for a range picked after it', async () => {
    pageState.url = new URL('http://localhost/history?session=2026-10-05T10:00:00Z');
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-10-31' });
    stubFetch((_, url) =>
      url.startsWith('/stats/recent') ? Response.json([row(1, '2026-10-05T10:00:00Z')]) : undefined
    );
    const { container } = render(HistoryPage);
    await screen.findByText('Track 1');
    expect(container.querySelector('[data-session-target]')).not.toBeNull();
    toOctober();
    await settle();
    expect(screen.getByText('Track 1')).toBeInTheDocument();
    expect(container.querySelector('[data-session-target]')).toBeNull();
  });

  it('keeps the date it was opened with while the range only moves on by itself', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      vi.setSystemTime(new Date('2026-12-25T12:00:00Z'));
      pageState.url = new URL('http://localhost/history?date=2026-10-05');
      range.set({ kind: 'rolling', key: '24h' });
      const seen = stubFetch((_, url) =>
        url.startsWith('/stats/recent') ? Response.json([row(1, '2026-10-05T10:00:00Z')]) : undefined
      );
      render(HistoryPage);
      await screen.findByText('Track 1');
      vi.setSystemTime(new Date('2026-12-25T13:00:00Z'));
      refreshNow();
      await settle();
      expect(dateField().value).toBe('2026-10-05');
      expect(seen).toHaveLength(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps the date it was opened with while the scope of a share arrives', async () => {
    pageState.url = new URL('http://localhost/s/TOK/history?date=2026-10-05');
    const seen = stubFetch((_, url) =>
      url.startsWith('/shared/TOK/recent') ? Response.json([row(1, '2026-10-05T10:00:00Z')]) : undefined
    );
    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Track 1');
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
    await settle();
    expect(dateField().value).toBe('2026-10-05');
    expect(seen).toHaveLength(1);
  });

  it('says so when a load is refused although the sign-in holds', async () => {
    stubFetch((_, url) =>
      url === '/auth/me'
        ? Response.json({ username: 'paul', is_admin: false, timezone: 'UTC' })
        : new Response(null, { status: 401 })
    );
    render(HistoryPage);
    expect(await screen.findByText('Could not load your listening history. Please try again.'))
      .toBeInTheDocument();
  });

  it('follows the narrowed range of a share and asks nothing new when its scope arrives', async () => {
    const seen = stubFetch((_, url) =>
      url.startsWith('/shared/TOK/recent') ? Response.json([row(1, '2026-11-05T10:00:00Z')]) : undefined
    );
    render(HistoryPage, { token: 'TOK' });
    await screen.findByText('Track 1');
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
    await settle();
    expect(seen).toEqual(['GET /shared/TOK/recent?limit=50']);
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    await waitFor(() =>
      expect(seen.at(-1)).toBe('GET /shared/TOK/recent?limit=50&start=2026-11-01&end=2026-12-01')
    );
    expect(seen).toHaveLength(2);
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
