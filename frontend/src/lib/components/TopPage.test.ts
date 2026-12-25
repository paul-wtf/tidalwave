import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi, afterEach } from 'vitest';
import TopPage from './TopPage.svelte';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { range } from '#lib/stores/range.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';

describe('TopPage', () => {
  afterEach(() => {
    range.set({ kind: 'rolling', key: '30d' });
    sharedRange.set(null);
    sharedScope.set(null);
  });

  it('ignores a response that arrives after a newer request', async () => {
    const isSeptember = (u: URL) => u.searchParams.get('start') === '2026-09-01';
    range.set({ kind: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const { release } = stubDeferredFetch(
      (u) => {
        if (u.pathname === '/stats/metrics-over-time') return [];
        if (u.pathname !== '/stats/top-artists') return undefined;
        return [{ artist: isSeptember(u) ? 'Old' : 'New', count: 1, image_url: null }];
      },
      isSeptember
    );
    render(TopPage, { props: { kind: 'artists' } });
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
    await screen.findByText('New');
    release();
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.getByText('New')).toBeInTheDocument();
    expect(screen.queryByText('Old')).toBeNull();
  });

  it('a shared view asks for the bucket of its range', async () => {
    const { calls } = mockApi({ '/shared/TOK/metrics-over-time': [], '/shared/TOK/top-artists': [] });
    const metrics = () => calls.filter((c) => c.startsWith('/shared/TOK/metrics-over-time'));
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    const narrowed = render(TopPage, { props: { kind: 'artists', token: 'TOK' } });
    await waitFor(() => expect(metrics()).toEqual([expect.stringContaining('bucket=day')]));
    narrowed.unmount();

    calls.length = 0;
    sharedRange.set(null);
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
    render(TopPage, { props: { kind: 'artists', token: 'TOK' } });
    await waitFor(() => expect(metrics()).toEqual([expect.stringContaining('bucket=month')]));
  });

  it('labels tracks with their artist so same-titled songs are distinguishable', async () => {
    mockApi({
      '/stats/metrics-over-time': [],
      '/stats/top-tracks': [
        { track: 'Paradise', artist: 'Coldplay', count: 12 },
        { track: 'Paradise', artist: 'George Ezra', count: 7 }
      ]
    });

    render(TopPage, { props: { kind: 'tracks' } });
    await waitFor(() => expect(screen.getByText('Paradise — Coldplay')).toBeInTheDocument());
    expect(screen.getByText('Paradise — George Ezra')).toBeInTheDocument();
  });

  it('labels shared tracks with their artist as well', async () => {
    const { calls } = mockApi({
      '/shared/TOK/metrics-over-time': [],
      '/shared/TOK/top-tracks': [{ track: 'Paradise', artist: 'Coldplay', count: 12 }]
    });

    render(TopPage, { props: { kind: 'tracks', token: 'TOK' } });
    await waitFor(() => expect(screen.getByText('Paradise — Coldplay')).toBeInTheDocument());
    expect(calls.every((c) => c.startsWith('/shared/TOK/'))).toBe(true);
  });

  it('opens the collage from the albums page with the albums of the range', async () => {
    HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
    mockApi({
      '/stats/metrics-over-time': [],
      '/stats/top-albums': [{ album: 'Discovery', artist: 'Daft Punk', count: 12, image_url: null }]
    });
    render(TopPage, { props: { kind: 'albums' } });
    await screen.findByText('Discovery — Daft Punk');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Collage' }));
    expect(screen.getByRole('dialog', { name: 'Cover collage' })).toBeInTheDocument();
    expect(screen.getByText('Only 1 album in this range.')).toBeInTheDocument();
  });

  it('offers the collage in a share view', async () => {
    const { calls } = mockApi({
      '/shared/TOK/metrics-over-time': [],
      '/shared/TOK/top-albums': [{ album: 'Discovery', artist: 'Daft Punk', count: 12, image_url: null }]
    });
    render(TopPage, { props: { kind: 'albums', token: 'TOK' } });
    await screen.findByText('Discovery — Daft Punk');
    expect(screen.getByRole('button', { name: 'Collage' })).toBeInTheDocument();
    expect(calls.every((c) => c.startsWith('/shared/TOK/'))).toBe(true);
  });

  it.each(['artists', 'tracks'] as const)('has no collage on the %s page', async (kind) => {
    mockApi({ '/stats/metrics-over-time': [], '/stats/top-artists': [], '/stats/top-tracks': [] });
    render(TopPage, { props: { kind } });
    await screen.findAllByText('No data yet.');
    expect(screen.queryByRole('button', { name: 'Collage' })).not.toBeInTheDocument();
  });

  it('disables the collage while the range has no albums', async () => {
    mockApi({ '/stats/metrics-over-time': [], '/stats/top-albums': [] });
    render(TopPage, { props: { kind: 'albums' } });
    await screen.findAllByText('No data yet.');
    expect(screen.getByRole('button', { name: 'Collage' })).toBeDisabled();
  });

  it('switches the artists page between the list and the race', async () => {
    const { calls } = mockApi({
      '/stats/metrics-over-time': [],
      '/stats/top-artists': [{ artist: 'Kavinsky', count: 12, image_url: null }],
      '/stats/artist-race': {
        bucket: 'day', periods: ['2026-10-01T00:00:00', '2026-11-01T00:00:00'],
        artists: [{ artist: 'Kavinsky', image_url: null, totals: [5, 12] }]
      }
    });
    render(TopPage, { props: { kind: 'artists' } });
    await screen.findByText('Kavinsky');
    expect(screen.getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true');
    expect(calls.some((c) => c.includes('artist-race'))).toBe(false);

    await userEvent.click(screen.getByRole('button', { name: 'Race' }));
    await screen.findByRole('slider', { name: 'Position in the race' });
    expect(screen.getByRole('button', { name: 'Race' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.queryByRole('heading', { name: 'Top Artists' })).toBeNull();
    expect(calls.filter((c) => c.includes('artist-race'))).toHaveLength(1);

    await userEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(screen.getByRole('heading', { name: 'Top Artists' })).toBeInTheDocument();
  });

  it('offers the race in a share view', async () => {
    const { calls } = mockApi({
      '/shared/TOK/metrics-over-time': [],
      '/shared/TOK/top-artists': [{ artist: 'Kavinsky', count: 12, image_url: null }],
      '/shared/TOK/artist-race': {
        bucket: 'month', periods: ['2026-10-01T00:00:00', '2026-11-01T00:00:00'],
        artists: [{ artist: 'Kavinsky', image_url: null, totals: [5, 12] }]
      }
    });
    render(TopPage, { props: { kind: 'artists', token: 'TOK' } });
    await screen.findByText('Kavinsky');
    await userEvent.click(screen.getByRole('button', { name: 'Race' }));
    await screen.findByRole('slider');
    expect(calls.every((c) => c.startsWith('/shared/TOK/'))).toBe(true);
  });

  it.each(['tracks', 'albums'] as const)('has no race on the %s page', async (kind) => {
    mockApi({ '/stats/metrics-over-time': [], '/stats/top-tracks': [], '/stats/top-albums': [] });
    render(TopPage, { props: { kind } });
    await screen.findAllByText('No data yet.');
    expect(screen.queryByRole('button', { name: 'Race' })).toBeNull();
  });

  it('sorts top artists by time and switches trend bucket', async () => {
    const { calls } = mockApi({
      '/stats/metrics-over-time': [],
      '/stats/top-artists': [{ artist: 'Kavinsky', count: 12, seconds: 5400, image_url: null }]
    });
    render(TopPage, { props: { kind: 'artists' } });
    await screen.findByText('Kavinsky');

    await userEvent.click(screen.getByRole('button', { name: 'Time' }));
    await waitFor(() => expect(screen.getByText('1h 30m')).toBeInTheDocument());
    expect(calls.some((c) => c.includes('/stats/top-artists') && c.includes('sort=time'))).toBe(true);

    await userEvent.selectOptions(screen.getByLabelText('Bucket'), 'week');
    await waitFor(() =>
      expect(calls.some((c) => c.includes('/stats/metrics-over-time') && c.includes('bucket=week'))).toBe(true)
    );
  });
});
