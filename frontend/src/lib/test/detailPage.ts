import { act, render, screen, waitFor, within } from '@testing-library/svelte';
import type { Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { lastDays } from '#lib/days.ts';
import { auth } from '#lib/stores/auth.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import { selectedSpan } from '#lib/stores/shell.ts';
import { stubDeferredFetch } from './deferredFetch.ts';
import { mockApi } from './mockApi.ts';
import { setUrl } from './pageState.ts';

export const NOW = new Date('2026-12-25T12:00:00Z');
const TODAY = '2026-12-25';
export const HOURS = Array.from({ length: 24 }, (_, h) => (h === 20 ? 30 : 1));
export const DAYS = [1, 1, 1, 1, 1, 9, 1];

export const heading = () => screen.getByRole('heading', { level: 1 });
export const block = (title: string) =>
  within(screen.getByRole('heading', { level: 2, name: title }).closest('section')!);
const settle = () => new Promise((r) => setTimeout(r, 50));
const vertices = (path: Element | null) => path?.getAttribute('d')?.match(/[ML]/g)?.length ?? 0;

type Kind = 'album' | 'track' | 'genre';
type Bodies = Record<string, unknown>;

/** `bodies` answers the endpoints of the page by their last part, for the item with this name. */
export function detailPageKit({ Page, kind, name, bodies }: {
  Page: Component<{ token?: string }>;
  kind: Kind;
  name: string;
  bodies: (name: string, detail?: object) => Bodies;
}) {
  const artist: Record<string, string> = kind === 'genre' ? {} : { artist: 'Daft Punk' };
  const url = (item: string) =>
    new URL(`http://localhost/${kind}?${new URLSearchParams({ ...artist, [kind]: item })}`);
  const requests = Object.keys(bodies(name)).length;
  const body = (u: URL, item: string, detail?: object) => bodies(item, detail)[u.pathname.split('/').pop()!];

  async function show(detail: object = {}, over: Bodies = {}, token?: string) {
    const prefix = token ? `/shared/${token}` : '/stats';
    const all = { ...bodies(name, detail), ...over };
    const api = mockApi(Object.fromEntries(Object.entries(all).map(([path, b]) => [`${prefix}/${path}`, b])));
    const view = render(Page, { token });
    await waitFor(() => expect(heading()).toBeInTheDocument());
    return { ...view, ...api, one: (selector: string) => view.container.querySelector<HTMLElement>(selector) };
  }

  function setup() {
    beforeEach(() => {
      vi.useFakeTimers({ toFake: ['Date'], now: NOW });
      setUrl(url(name));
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
  }

  function loadHistoryOf(from: string) {
    const fetchPage = globalThis.fetch;
    const days = [from, TODAY].map((d) => ({ period: `${d}T00:00:00`, count: 3 }));
    vi.stubGlobal('fetch', vi.fn(async () => Response.json(days)));
    const loaded = loadHistory(undefined, { last: TODAY });
    vi.stubGlobal('fetch', fetchPage);
    return loaded;
  }

  function describeCommon() {
    describe('like every detail page', () => {
      it('has no bucket switch', async () => {
        const { one } = await show();
        expect(screen.queryByRole('button', { name: /^(day|week|month)$/i })).toBeNull();
        expect(one('.glass')).toBeNull();
      });

      it('says how many listens have no known length', async () => {
        await show({ unknown_duration_listens: 34 });
        expect(screen.getByText('34 listens without a known length')).toBeInTheDocument();
      });

      it('names no time while durations resolve', async () => {
        const { one } = await show({ seconds: 0 });
        expect(one('.sentence')).toHaveTextContent(/^1,234 plays\./);
        expect(screen.getByText('resolving the durations of these listens…')).toBeInTheDocument();
      });

      it('shows the not-found text on 404', async () => {
        mockApi({});
        render(Page);
        expect(await screen.findByText(`Nothing found for ${name}.`)).toBeInTheDocument();
      });

      it('replaces the numbers with a message when a new range fails, and recovers', async () => {
        await show();
        const working = globalThis.fetch;
        vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
        range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
        expect(await screen.findByText('Could not load this page. Please try again.')).toBeInTheDocument();
        expect(screen.queryByRole('heading')).toBeNull();
        vi.stubGlobal('fetch', working);
        range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
        await waitFor(() => expect(heading()).toBeInTheDocument());
        expect(screen.queryByText(/^Could not load/)).toBeNull();
      });

      it('asks every endpoint for the item inside the selected range', async () => {
        const { calls } = await show();
        expect(calls).toHaveLength(requests);
        for (const call of calls) {
          const asked = new URL(call, 'http://localhost').searchParams;
          expect(asked.get(kind)).toBe(name);
          expect(asked.get('artist')).toBe(artist.artist ?? null);
          expect(asked.get('start')).toBe('2026-11-26');
        }
      });

      it('sends the narrowed range of a share', async () => {
        sharedScope.set({ span: { from: '2026-01-01', to: TODAY }, tz: 'UTC' });
        sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
        const { calls } = await show({}, {}, 't');
        expect(calls).toHaveLength(requests);
        for (const call of calls) {
          expect(call).toContain('start=2026-11-01');
          expect(call).toContain('end=2026-12-01');
        }
      });

      it('reads from the shared endpoints and links under the share', async () => {
        const { calls } = await show({}, {}, 'tok');
        expect(calls.length).toBeGreaterThan(0);
        expect(calls.every((c) => c.startsWith('/shared/tok/') && !c.includes('start='))).toBe(true);
        const inPage = screen.getAllByRole('link').map((a) => a.getAttribute('href')!)
          .filter((href) => href.startsWith('/'));
        expect(inPage).toContain('/s/tok/artist?artist=Daft+Punk');
        expect(inPage.every((href) => href.startsWith('/s/tok/'))).toBe(true);
      });

      it('never shows the numbers of one share under another', async () => {
        const { release } = stubDeferredFetch(
          (u) => body(u, name, { listens: u.pathname.startsWith('/shared/one/') ? 111 : 222 }),
          (u) => u.pathname.startsWith('/shared/two/')
        );
        const { container, rerender } = render(Page, { token: 'one' });
        expect(await screen.findByText('111 plays')).toBeInTheDocument();
        await rerender({ token: 'two' });
        await settle();
        expect(container).toHaveTextContent(/^$/);
        release();
        expect(await screen.findByText('222 plays')).toBeInTheDocument();
      });

      it('loads the new item when the URL changes', async () => {
        const { calls } = await show();
        setUrl(url('Other'));
        await waitFor(() => expect(
          calls.some((c) => c.startsWith(`/stats/${kind}?`) && c.includes(`${kind}=Other`))
        ).toBe(true));
      });

      it('ignores a slow response for the previous URL', async () => {
        const { release } = stubDeferredFetch(
          (u) => body(u, u.searchParams.get(kind)!), (u) => u.searchParams.get(kind) === 'Slow'
        );
        setUrl(url('Slow'));
        render(Page);
        await settle();
        setUrl(url('Fast'));
        await waitFor(() => expect(heading()).toHaveTextContent('Fast'));
        release();
        await settle();
        expect(heading()).toHaveTextContent('Fast');
      });

      it('keeps numbers, ridge and eyebrow of the old range until the new one is there', async () => {
        const [september, october] = [
          { from: '2026-09-01', to: '2026-09-30' }, { from: '2026-10-01', to: '2026-10-31' }
        ];
        range.set({ kind: 'custom', ...september });
        const { release } = stubDeferredFetch(
          (u) => body(u, name, { listens: u.searchParams.get('start') === '2026-09-01' ? 111 : 222 }),
          (u) => u.searchParams.get('start') === '2026-10-01'
        );
        const { container } = render(Page);
        const one = (selector: string) => container.querySelector(selector);
        await screen.findByText('111 plays');
        range.set({ kind: 'custom', ...october });
        await act(() => loadHistoryOf('2024-06-10'));
        await act(() => selectedSpan.set({ span: october, today: TODAY }));
        expect(one('.page-head')).toHaveAttribute('aria-busy', 'true');
        expect(screen.getByText('111 plays')).toBeInTheDocument();
        expect(one('.eyebrow')).toHaveTextContent(`${kind} · sep 1 – sep 30`);
        expect(vertices(one('path.front'))).toBe(30);
        release();
        await screen.findByText('222 plays');
        expect(one('.page-head')).toHaveAttribute('aria-busy', 'false');
        expect(one('.eyebrow')).toHaveTextContent(`${kind} · oct 1 – oct 31`);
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
        const { calls } = await show();
        expect(calls).toHaveLength(requests);
        await act(change);
        await settle();
        expect(calls).toHaveLength(requests);
      });

      it.each([
        ['asks for the ridge of all time once more, by day, when a short history arrives', '2026-12-01', ['month', 'day']],
        ['asks for the ridge of all time once more, by week, when a longer one arrives', '2026-01-01', ['month', 'week']],
        ['does not load all time again when a long history arrives', '2019-01-01', ['month']]
      ])('%s', async (_, from, buckets) => {
        range.set({ kind: 'rolling', key: 'all' });
        const { calls, one } = await show();
        await act(() => loadHistoryOf(from));
        await settle();
        const asked = calls.filter((c) => c.startsWith('/stats/metrics-over-time?'))
          .map((c) => new URL(c, 'http://localhost').searchParams.get('bucket'));
        expect(asked).toEqual(buckets);
        expect(calls).toHaveLength(requests - 1 + buckets.length);
        expect(one('.page-head')).toHaveAttribute('aria-busy', 'false');
      });
    });
  }

  return { show, setup, describeCommon, url, vertices };
}
