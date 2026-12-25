import { fireEvent, render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import Discoveries from './Discoveries.svelte';

const data = {
  new_artists: [{ artist: 'Justice', first_listen: '2026-10-02T12:00:00Z', listens: 4, image_url: null }],
  new_tracks_count: 17,
  new_tracks: [{ track: 'D.A.N.C.E.', artist: 'Justice', first_listen: '2026-10-02T12:00:00Z', listens: 1 }],
  rediscoveries: [{ artist: 'Moby', previous_listen: '2025-01-03T12:00:00Z', gap_days: 400, listens: 2 }]
};
const none = { new_artists: [], new_tracks_count: 0, new_tracks: [], rediscoveries: [] };

describe('Discoveries', () => {
  it('renders new artists, new tracks and rediscoveries', () => {
    render(Discoveries, { discoveries: data });
    expect(screen.getByRole('heading', { name: 'Discoveries' })).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Justice' })[0]).toHaveAttribute('href', '/artist?artist=Justice');
    expect(screen.getByText('4 listens, first heard 2026-10-02')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'New tracks (17)' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'D.A.N.C.E.' })).toHaveAttribute(
      'href', '/track?artist=Justice&track=D.A.N.C.E.');
    expect(screen.getByRole('link', { name: 'Moby' })).toBeInTheDocument();
    expect(screen.getByText(/back after 400 days, last heard 2025-01-03/)).toBeInTheDocument();
  });

  it('prefixes links in share mode', () => {
    render(Discoveries, { discoveries: data, base: '/s/tok' });
    expect(screen.getAllByRole('link', { name: 'Justice' })[0]).toHaveAttribute(
      'href', '/s/tok/artist?artist=Justice');
  });

  it('renders tracks whose artist and title concatenate to the same text', () => {
    const twins = {
      ...none,
      new_tracks_count: 2,
      new_tracks: [
        { track: 'ab', artist: 'c', first_listen: '2026-10-02T12:00:00Z', listens: 1 },
        { track: 'a', artist: 'bc', first_listen: '2026-10-02T12:00:00Z', listens: 1 }
      ]
    };
    render(Discoveries, { discoveries: twins });
    expect(screen.getAllByRole('link', { name: /^(ab|a)$/ })).toHaveLength(2);
  });

  it('shows an empty state per list', () => {
    render(Discoveries, { discoveries: none });
    expect(screen.getByText('No new artists in this range.')).toBeInTheDocument();
    expect(screen.getByText('No new tracks in this range.')).toBeInTheDocument();
    expect(screen.getByText('No rediscoveries in this range.')).toBeInTheDocument();
  });

  const tracks = (prefix: string, n: number) => ({
    ...none,
    new_tracks_count: 31,
    new_tracks: Array.from({ length: n }, (_, i) => (
      { track: `${prefix} ${i + 1}`, artist: 'Justice', first_listen: '2026-10-02T12:00:00Z', listens: 1 }
    ))
  });
  const shown = () => screen.queryAllByRole('link', { name: /^(Song|Other) \d+$/ }).map((a) => a.textContent);

  it('lists five new tracks and the rest behind show all', async () => {
    render(Discoveries, { discoveries: tracks('Song', 8) });
    expect(screen.getByRole('heading', { name: 'New tracks (31)' })).toBeInTheDocument();
    expect(shown()).toHaveLength(5);
    const button = screen.getByRole('button', { name: 'show all (8)' });
    expect(button).toHaveAttribute('aria-expanded', 'false');
    button.focus();
    await fireEvent.click(button);
    expect(shown()).toHaveLength(8);
    expect(button).toHaveFocus();
    expect(button).toHaveTextContent('show less');
    expect(button).toHaveAttribute('aria-expanded', 'true');
    await fireEvent.click(button);
    expect(shown()).toHaveLength(5);
  });

  it('offers no button for five new tracks', () => {
    render(Discoveries, { discoveries: tracks('Song', 5) });
    expect(shown()).toHaveLength(5);
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('is short again after the data changes', async () => {
    const { rerender } = render(Discoveries, { discoveries: tracks('Song', 8) });
    await fireEvent.click(screen.getByRole('button', { name: 'show all (8)' }));
    await rerender({ discoveries: tracks('Other', 8) });
    expect(shown()).toEqual(['Other 1', 'Other 2', 'Other 3', 'Other 4', 'Other 5']);
    expect(screen.getByRole('button', { name: 'show all (8)' })).toBeInTheDocument();
  });

  const monthly = [
    { month: '2026-09', new_listens: 1, total_listens: 100, rate: 0.01 },
    { month: '2026-10', new_listens: 5, total_listens: 20, rate: 0.25 }
  ];
  const chart = () => screen.queryByRole('img', { name: 'Share of listens from new artists per month' });

  it('shows the monthly discovery rate', () => {
    render(Discoveries, { discoveries: data, monthly });
    expect(screen.getByRole('heading', { name: 'Monthly discovery rate' })).toBeInTheDocument();
    const bars = Array.from(chart()!.children) as HTMLElement[];
    expect(bars.map((b) => b.title)).toEqual(['2026-09: 1% new (1/100)', '2026-10: 25% new (5/20)']);
    expect(bars.map((b) => (b.firstElementChild as HTMLElement).style.height)).toEqual(['4%', '25%']);
    expect(screen.getByText('2026-09')).toBeInTheDocument();
    expect(screen.getByText('2026-10')).toBeInTheDocument();
  });

  it('shows no chart without months', () => {
    render(Discoveries, { discoveries: data, monthly: [] });
    expect(chart()).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Monthly discovery rate' })).toBeNull();
  });

  it('shows the hint for all time and still the monthly rate', () => {
    render(Discoveries, { discoveries: null, allTime: true, monthly });
    expect(screen.getByRole('heading', { level: 3, name: 'Discoveries' })).toBeInTheDocument();
    expect(screen.getByText('Pick a range to see discoveries.')).toBeInTheDocument();
    expect(screen.queryByRole('list')).toBeNull();
    expect(screen.queryByRole('heading', { name: 'New artists' })).toBeNull();
    expect(chart()).not.toBeNull();
  });

  it('shows neither lists nor hint while there is no data', () => {
    render(Discoveries, { discoveries: null, monthly });
    expect(screen.queryByText('Pick a range to see discoveries.')).toBeNull();
    expect(screen.queryByRole('heading', { name: 'New artists' })).toBeNull();
    expect(chart()).not.toBeNull();
  });
});
