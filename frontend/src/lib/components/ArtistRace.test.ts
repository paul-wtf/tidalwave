import { render, screen, waitFor, fireEvent } from '@testing-library/svelte';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mockApi } from '#lib/test/mockApi.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { range } from '#lib/stores/range.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import ArtistRace from './ArtistRace.svelte';

const race = {
  bucket: 'day',
  periods: ['2026-11-01T00:00:00', '2026-11-02T00:00:00', '2026-11-04T00:00:00'],
  artists: [
    { artist: 'Late', image_url: null, totals: [1, 3, 7] },
    { artist: 'Steady', image_url: null, totals: [2, 4, 4] },
    { artist: 'Early', image_url: null, totals: [3, 3, 3] }
  ]
};
const row = (name: string) => screen.getByText(name).closest<HTMLElement>('li')!;
const places = () => ['Late', 'Steady', 'Early'].map((n) => row(n).dataset.rank);
const allowMotion = () =>
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: false, media: query }));

describe('ArtistRace', () => {
  beforeEach(() => range.set({ kind: 'rolling', key: '30d' }));
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    sharedRange.set(null);
    sharedScope.set(null);
  });

  it('a shared view sends the narrowed range', async () => {
    sharedScope.set({ span: { from: '2026-01-01', to: '2026-12-25' }, tz: 'UTC' });
    sharedRange.set({ from: '2026-11-01', to: '2026-11-30' });
    const { calls } = mockApi({ '/shared/t/artist-race': race });
    render(ArtistRace, { token: 't' });
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toContain('start=2026-11-01');
    expect(calls[0]).toContain('end=2026-12-01');
  });

  it('opens on the final standings with the last date', async () => {
    mockApi({ '/stats/artist-race': race });
    render(ArtistRace);
    await waitFor(() => expect(screen.getByText('Late')).toBeInTheDocument());
    expect(places()).toEqual(['0', '1', '2']);
    expect(screen.getByText('4 Nov 2026')).toBeInTheDocument();
    expect(row('Late')).toHaveTextContent('7');
    expect(row('Late').querySelector<HTMLElement>('.fill')!.style.width).toBe('100%');
    expect(row('Early').style.getPropertyValue('--place')).toBe('2');
  });

  it('asks once, with the range and its bucket', async () => {
    const { calls } = mockApi({ '/stats/artist-race': race });
    render(ArtistRace);
    await waitFor(() => expect(screen.getByText('Late')).toBeInTheDocument());
    expect(calls).toHaveLength(1);
    expect(calls[0]).toContain('/stats/artist-race?');
    expect(calls[0]).toContain('bucket=day');
    expect(calls[0]).toContain('start=');
  });

  it('follows the scrubber', async () => {
    mockApi({ '/stats/artist-race': race });
    render(ArtistRace);
    const scrubber = await screen.findByRole('slider', { name: 'Position in the race' });
    expect(scrubber).toHaveAttribute('max', '2');
    await fireEvent.input(scrubber, { target: { value: '0' } });
    expect(screen.getByText('1 Nov 2026')).toBeInTheDocument();
    expect(places()).toEqual(['2', '1', '0']);
    expect(row('Early')).toHaveTextContent('3');
    expect(scrubber).toHaveAttribute('aria-valuetext', '1 Nov 2026');
  });

  it('shows the standings without Play or scrubber when there is one period', async () => {
    allowMotion();
    mockApi({ '/stats/artist-race': {
      bucket: 'month', periods: ['2026-11-01T00:00:00'],
      artists: [
        { artist: 'Late', image_url: null, totals: [7] },
        { artist: 'Early', image_url: null, totals: [3] }
      ]
    } });
    render(ArtistRace);
    await waitFor(() => expect(screen.getByText('Late')).toBeInTheDocument());
    expect(row('Late').dataset.rank).toBe('0');
    expect(row('Late')).toHaveTextContent('7');
    expect(screen.getByText('Nov 2026')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Play' })).toBeNull();
    expect(screen.queryByRole('slider')).toBeNull();
  });

  it('shows only the scrubber under reduced motion', async () => {
    mockApi({ '/stats/artist-race': race });
    render(ArtistRace);
    await screen.findByRole('slider');
    expect(screen.queryByRole('button', { name: 'Play' })).toBeNull();
  });

  it('plays from the start, bucket by bucket, and stops at the end', async () => {
    allowMotion();
    mockApi({ '/stats/artist-race': race });
    render(ArtistRace);
    const play = await screen.findByRole('button', { name: 'Play' });
    vi.useFakeTimers();
    await fireEvent.click(play);
    expect(screen.getByText('1 Nov 2026')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Pause' })).toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(700);
    expect(screen.getByText('2 Nov 2026')).toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(700);
    expect(screen.getByText('4 Nov 2026')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Play' })).toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(2000);
    expect(screen.getByText('4 Nov 2026')).toBeInTheDocument();
  });

  it('pauses where it is', async () => {
    allowMotion();
    mockApi({ '/stats/artist-race': race });
    render(ArtistRace);
    const play = await screen.findByRole('button', { name: 'Play' });
    vi.useFakeTimers();
    await fireEvent.click(play);
    await vi.advanceTimersByTimeAsync(700);
    await fireEvent.click(screen.getByRole('button', { name: 'Pause' }));
    await vi.advanceTimersByTimeAsync(3000);
    expect(screen.getByText('2 Nov 2026')).toBeInTheDocument();
  });

  it('labels monthly buckets with the month', async () => {
    mockApi({ '/stats/artist-race': { ...race, bucket: 'month', periods: ['2026-09-01T00:00:00', '2026-10-01T00:00:00', '2026-11-01T00:00:00'] } });
    render(ArtistRace);
    await waitFor(() => expect(screen.getByText('Nov 2026')).toBeInTheDocument());
  });

  it('asks a share for its own bucket and links inside it', async () => {
    sharedScope.set({ span: { from: '2024-01-01', to: '2026-12-25' }, tz: 'UTC' });
    const { calls } = mockApi({ '/shared/tok/artist-race': race });
    render(ArtistRace, { token: 'tok' });
    await waitFor(() => expect(screen.getByText('Late')).toBeInTheDocument());
    expect(calls).toEqual(['/shared/tok/artist-race?bucket=month']);
    expect(screen.getByRole('link', { name: 'Late' })).toHaveAttribute('href', '/s/tok/artist?artist=Late');
  });

  it('has a section head with the date and no card', async () => {
    mockApi({ '/stats/artist-race': race });
    const { container } = render(ArtistRace);
    const head = (await screen.findByText('4 Nov 2026')).parentElement!;
    expect(head).toContainElement(screen.getByRole('heading', { level: 2, name: 'Race' }));
    expect(container.querySelector('.glass')).toBeNull();
  });

  it('keeps the old totals in their unit until those of the new sort arrive', async () => {
    const { release } = stubDeferredFetch(
      (u) => (u.searchParams.has('sort')
        ? { ...race, artists: [{ artist: 'Late', image_url: null, totals: [60, 60, 5400] }] } : race),
      (u) => u.searchParams.has('sort')
    );
    const { rerender } = render(ArtistRace, { sort: 'listens' });
    await screen.findByText('Late');
    await rerender({ sort: 'time' });
    expect(row('Late').querySelector('.count')).toHaveTextContent(/^7$/);
    release();
    await waitFor(() => expect(row('Late').querySelector('.count')).toHaveTextContent('1h 30m'));
  });

  it('is busy while another sort or range loads', async () => {
    const { release } = stubDeferredFetch(
      () => race, (u) => u.searchParams.has('sort') || u.searchParams.get('start') === '2026-10-01'
    );
    const { container, rerender } = render(ArtistRace, { sort: 'listens' });
    const busy = () => container.querySelector('section')!.getAttribute('aria-busy');
    await screen.findByText('Late');
    expect(busy()).toBe('false');
    await rerender({ sort: 'time' });
    expect(busy()).toBe('true');
    release();
    await waitFor(() => expect(busy()).toBe('false'));
    await rerender({ sort: 'listens' });
    await waitFor(() => expect(busy()).toBe('false'));
    range.set({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
    await waitFor(() => expect(busy()).toBe('true'));
    expect(screen.getByText('Late')).toBeInTheDocument();
    release();
    await waitFor(() => expect(busy()).toBe('false'));
  });

  it('is busy again after a failed race, until the next one answers', async () => {
    const { release } = stubDeferredFetch(
      (u) => (u.searchParams.has('sort') ? race : undefined), (u) => u.searchParams.has('sort')
    );
    const { container, rerender } = render(ArtistRace, { sort: 'listens' });
    const busy = () => container.querySelector('section')!.getAttribute('aria-busy');
    await screen.findByText('Could not load the race. Please try again.');
    expect(busy()).toBe('false');
    await rerender({ sort: 'time' });
    expect(busy()).toBe('true');
    expect(screen.queryByText('Could not load the race. Please try again.')).toBeNull();
    release();
    await screen.findByText('Late');
    expect(busy()).toBe('false');
  });

  it('drops the date of the race before when the next one fails', async () => {
    const { release } = stubDeferredFetch(
      (u) => (u.searchParams.has('sort') ? undefined : race), (u) => u.searchParams.has('sort')
    );
    const { rerender } = render(ArtistRace, { sort: 'listens' });
    await screen.findByText('4 Nov 2026');
    await rerender({ sort: 'time' });
    release();
    await screen.findByText('Could not load the race. Please try again.');
    expect(screen.queryByText('4 Nov 2026')).toBeNull();
  });

  it('shows no rows for an empty range, and has an error state', async () => {
    mockApi({ '/stats/artist-race': { bucket: 'day', periods: [], artists: [] } });
    const { container, unmount } = render(ArtistRace);
    await waitFor(() => expect(container.querySelector('section')).toHaveAttribute('aria-busy', 'false'));
    expect(container.querySelector('li')).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
    unmount();
    mockApi({});
    render(ArtistRace);
    await waitFor(() => expect(screen.getByText('Could not load the race. Please try again.')).toBeInTheDocument());
  });
});
