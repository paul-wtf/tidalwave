import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import Sessions from './Sessions.svelte';

const habits = {
  session_count: 1204,
  avg_session_minutes: 28.5,
  avg_session_tracks: 7.2,
  top_openers: [{ track: 'Nightcall', artist: 'Kavinsky', count: 3 }],
  repeat_streaks: [{ track: 'Aerodynamic', artist: 'Daft Punk', count: 4, started_at: '2026-10-05T10:00:00Z' }],
  monthly_discovery: [{ month: '2026-10', new_listens: 5, total_listens: 20, rate: 0.25 }]
};

describe('Sessions', () => {
  it('shows the session count and the averages', () => {
    render(Sessions, { habits });
    expect(screen.getByRole('heading', { level: 3, name: 'Sessions' })).toBeInTheDocument();
    expect(screen.getByText('1,204')).toBeInTheDocument();
    expect(screen.getByText('28.5 min')).toBeInTheDocument();
    expect(screen.getByText('7.2')).toBeInTheDocument();
  });

  it('lists the usual openers and the repeat streaks with their links', () => {
    render(Sessions, { habits });
    expect(screen.getByRole('heading', { level: 4, name: 'Top session openers' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Nightcall' }))
      .toHaveAttribute('href', '/track?artist=Kavinsky&track=Nightcall');
    expect(screen.getByRole('link', { name: 'Kavinsky' })).toHaveAttribute('href', '/artist?artist=Kavinsky');
    expect(screen.getByText('3×')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 4, name: 'On repeat' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Aerodynamic' }))
      .toHaveAttribute('href', '/track?artist=Daft+Punk&track=Aerodynamic');
    expect(screen.getByText(/— Daft Punk · 5 Oct 2026/)).toBeInTheDocument();
    expect(screen.getByText('4×')).toBeInTheDocument();
  });

  it('prefixes links in share mode', () => {
    render(Sessions, { habits, base: '/s/tok', tz: null });
    expect(screen.getByRole('link', { name: 'Nightcall' }))
      .toHaveAttribute('href', '/s/tok/track?artist=Kavinsky&track=Nightcall');
  });

  it('has an empty state per list', () => {
    render(Sessions, { habits: { ...habits, top_openers: [], repeat_streaks: [] } });
    expect(screen.getByText('None yet.')).toBeInTheDocument();
    expect(screen.getByText('No 3+ consecutive repeats in this range.')).toBeInTheDocument();
  });

  it('says so when the range has no sessions', () => {
    render(Sessions, { habits: { ...habits, session_count: 0 } });
    expect(screen.getByText('No listening sessions in this range yet.')).toBeInTheDocument();
    expect(screen.queryByRole('link')).toBeNull();
  });
});
