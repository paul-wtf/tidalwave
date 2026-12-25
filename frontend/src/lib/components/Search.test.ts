import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import Search from './Search.svelte';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { auth } from '#lib/stores/auth.ts';
import { range } from '#lib/stores/range.ts';
import { goto } from '$app/navigation';

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

const results = {
  artists: [
    { artist: 'Daft Punk', count: 79, image_url: null },
    { artist: 'Daftside', count: 0, image_url: null }
  ],
  albums: [{ album: 'Daft Club', artist: 'Daft Punk', count: 12, image_url: null }],
  tracks: [{ track: 'Daftendirekt', artist: 'Daft Punk', count: 4 }]
};
const none = { artists: [], albums: [], tracks: [] };

describe('Search', () => {
  beforeEach(() => {
    vi.mocked(goto).mockClear();
    auth.set({ user: { username: 'u', timezone: 'UTC' } as never, loading: false });
    range.set({ kind: 'rolling', key: '30d' });
  });
  afterEach(() => {
    sharedRange.set(null);
    sharedScope.set(null);
  });

  it('shows matching artists, albums and tracks for the selected range', async () => {
    const m = mockApi({ '/stats/search': results });
    render(Search);
    await userEvent.type(screen.getByRole('combobox', { name: 'Search' }), 'daft');
    expect(await screen.findByRole('option', { name: /Daft Punk 79/ })).toBeInTheDocument();
    expect(screen.getByRole('option', { name: /Daft Club/ })).toBeInTheDocument();
    expect(screen.getByRole('option', { name: /Daftendirekt/ })).toBeInTheDocument();
    expect(screen.getByText('Artists')).toBeInTheDocument();
    expect(screen.getByText('Albums')).toBeInTheDocument();
    expect(screen.getByText('Tracks')).toBeInTheDocument();
    const url = new URL(m.calls[0], 'http://localhost');
    expect(url.pathname).toBe('/stats/search');
    expect(url.searchParams.get('q')).toBe('daft');
    expect(url.searchParams.get('start')).not.toBeNull();
  });

  it('debounces: one request for a word typed in one go', async () => {
    const m = mockApi({ '/stats/search': results });
    render(Search);
    await userEvent.type(screen.getByRole('combobox'), 'daft');
    await screen.findByRole('option', { name: /Daft Club/ });
    expect(m.calls).toHaveLength(1);
  });

  it('a shared view sends the narrowed range', async () => {
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    const m = mockApi({ '/shared/t/search': results });
    render(Search, { props: { token: 't' } });
    await userEvent.type(screen.getByRole('combobox'), 'daft');
    await screen.findByRole('option', { name: /Daft Club/ });
    for (const call of m.calls) {
      expect(call).toContain('start=2026-11-01');
      expect(call).toContain('end=2026-12-01');
    }
  });

  it('searches again when the range changes and drops the answer of the old one', async () => {
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const isSeptember = (url: URL) => url.searchParams.get('start') === '2026-09-01';
    const d = stubDeferredFetch(
      (url) => ({
        ...none,
        artists: [{ artist: isSeptember(url) ? 'Before' : 'After', count: 1, image_url: null }]
      }),
      isSeptember
    );
    render(Search);
    await userEvent.type(screen.getByRole('combobox'), 'daft');
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
    await screen.findByRole('option', { name: /After/ });
    d.release();
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByRole('option', { name: /Before/ })).not.toBeInTheDocument();
    expect(screen.getByRole('option', { name: /After/ })).toBeInTheDocument();
  });

  it('drops a response that arrives after a newer one', async () => {
    const d = stubDeferredFetch(
      (url) =>
        url.searchParams.get('q') === 'da'
          ? { ...none, artists: [{ artist: 'Dana', count: 1, image_url: null }] }
          : results,
      (url) => url.searchParams.get('q') === 'da'
    );
    render(Search);
    const input = screen.getByRole('combobox');
    await userEvent.type(input, 'da');
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    await userEvent.type(input, 'ft');
    await screen.findByRole('option', { name: /Daft Club/ });
    d.release();
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByRole('option', { name: /Dana/ })).not.toBeInTheDocument();
    expect(screen.getByRole('option', { name: /Daft Club/ })).toBeInTheDocument();
  });

  it('moves through the results with the arrow keys and opens one with Enter', async () => {
    mockApi({ '/stats/search': results });
    render(Search);
    const input = screen.getByRole('combobox');
    await userEvent.type(input, 'daft');
    const first = await screen.findByRole('option', { name: /Daft Punk 79/ });
    expect(first).toHaveAttribute('aria-selected', 'true');
    await userEvent.keyboard('{ArrowDown}{ArrowDown}');
    const album = screen.getByRole('option', { name: /Daft Club/ });
    expect(album).toHaveAttribute('aria-selected', 'true');
    expect(input).toHaveAttribute('aria-activedescendant', album.id);
    await userEvent.keyboard('{ArrowUp}{ArrowUp}{ArrowUp}');
    expect(screen.getByRole('option', { name: /Daftendirekt/ })).toHaveAttribute('aria-selected', 'true');
    await userEvent.keyboard('{ArrowDown}{ArrowDown}{ArrowDown}{Enter}');
    expect(goto).toHaveBeenCalledWith('/album?artist=Daft+Punk&album=Daft+Club');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(input).toHaveValue('');
  });

  it('focuses with / and with Ctrl+K, and closes with Escape', async () => {
    mockApi({ '/stats/search': results });
    render(Search);
    const input = screen.getByRole('combobox');
    await userEvent.keyboard('/');
    expect(input).toHaveFocus();
    expect(input).toHaveValue('');
    await userEvent.type(input, 'daft');
    await screen.findByRole('listbox');
    await userEvent.keyboard('{Escape}');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(input).not.toHaveFocus();
    await userEvent.keyboard('{Control>}k{/Control}');
    expect(input).toHaveFocus();
  });

  it('keeps / as a character while typing in the field', async () => {
    mockApi({ '/stats/search': none });
    render(Search);
    const input = screen.getByRole('combobox');
    await userEvent.type(input, 'ac/dc');
    expect(input).toHaveValue('ac/dc');
  });

  it('says when nothing matches', async () => {
    mockApi({ '/stats/search': none });
    render(Search);
    await userEvent.type(screen.getByRole('combobox'), 'zzz');
    expect(await screen.findByText('No matches')).toBeInTheDocument();
  });

  it('leaves / to the first field when there are two', async () => {
    render(Search);
    render(Search, { props: { placement: 'sheet' } });
    await userEvent.keyboard('/');
    expect(screen.getAllByRole('combobox')[0]).toHaveFocus();
  });

  it.each([
    ['a click', () => userEvent.click(screen.getByRole('option', { name: /Daftendirekt/ }))],
    ['Enter', () => userEvent.keyboard('{Enter}')]
  ])('reports a result chosen with %s, so the sheet can close', async (_, choose) => {
    mockApi({ '/stats/search': results });
    const onnavigate = vi.fn();
    render(Search, { props: { placement: 'sheet', onnavigate } });
    await userEvent.type(screen.getByRole('combobox'), 'daft');
    const option = await screen.findByRole('option', { name: /Daftendirekt/ });
    option.addEventListener('click', (e) => e.preventDefault());
    await choose();
    expect(onnavigate).toHaveBeenCalledTimes(1);
  });

  it('searches the share and links into it when given a token', async () => {
    const m = mockApi({ '/shared/TOK/search': results });
    render(Search, { props: { token: 'TOK' } });
    await userEvent.type(screen.getByRole('combobox'), 'daft');
    const option = await screen.findByRole('option', { name: /Daftendirekt/ });
    expect(option).toHaveAttribute('href', '/s/TOK/track?artist=Daft+Punk&track=Daftendirekt');
    expect(m.calls).toEqual(['/shared/TOK/search?q=daft']);
  });
});
