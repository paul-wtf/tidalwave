import { render, screen, within } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import Milestones from './Milestones.svelte';

const reached = [
  { count: 500, played_at: '2023-03-09T12:00:00+00:00', track: 'Teardrop', artist: 'Massive Attack', album: 'Mezzanine' },
  { count: 1000, played_at: '2024-03-01T23:30:00+00:00', track: 'Nightcall', artist: 'Kavinsky', album: 'OutRun' }
];
const towards = { total: 1237, reached, next: { count: 2500, remaining: 1263 } };

const bar = () => screen.getByRole('progressbar', { name: 'Milestones' });
const fill = () => bar().querySelector<HTMLElement>('.fill')!.style.width;
const marks = () => Array.from(bar().querySelectorAll<HTMLElement>('.mark')).map((m) => m.style.left);

describe('Milestones', () => {
  it('shows progress towards the next milestone', () => {
    render(Milestones, { milestones: towards });
    expect(screen.getByRole('heading', { name: 'Milestones', level: 3 })).toBeInTheDocument();
    expect(bar()).toHaveAttribute('aria-valuemin', '0');
    expect(bar()).toHaveAttribute('aria-valuenow', '1237');
    expect(bar()).toHaveAttribute('aria-valuemax', '2500');
    expect(parseFloat(fill())).toBeCloseTo(49.48);
    expect(marks()).toEqual(['20%', '40%']);
    expect(screen.getByText('1,263 listens to go')).toBeInTheDocument();
    expect(screen.getByText('2,500')).toBeInTheDocument();
  });

  it('names the latest milestone with its links', () => {
    const { container } = render(Milestones, { milestones: towards, tz: 'Europe/Berlin' });
    const latest = within(container.querySelector<HTMLElement>('.latest')!);
    expect(latest.getByText('1,000th listen')).toBeInTheDocument();
    expect(latest.getByRole('link', { name: 'Nightcall' }))
      .toHaveAttribute('href', '/track?artist=Kavinsky&track=Nightcall');
    expect(latest.getByRole('link', { name: 'Kavinsky' })).toHaveAttribute('href', '/artist?artist=Kavinsky');
    expect(latest.getByText('2 Mar 2024')).toBeInTheDocument();

    const earlier = within(container.querySelector<HTMLElement>('details')!);
    expect(earlier.getByText('earlier milestones')).toBeInTheDocument();
    expect(earlier.getByText('500th listen')).toBeInTheDocument();
    expect(earlier.getByText('Teardrop').closest('a'))
      .toHaveAttribute('href', '/track?artist=Massive+Attack&track=Teardrop');
    expect(earlier.getByText('Massive Attack').closest('a'))
      .toHaveAttribute('href', '/artist?artist=Massive+Attack');
    expect(earlier.getByText('9 Mar 2023')).toBeInTheDocument();
    expect(earlier.queryByText('1,000th listen')).toBeNull();
  });

  it('keeps the links of a shared view under its base', () => {
    render(Milestones, { milestones: towards, base: '/s/tok' });
    expect(screen.getByRole('link', { name: 'Nightcall' }))
      .toHaveAttribute('href', '/s/tok/track?artist=Kavinsky&track=Nightcall');
  });

  it('ends at the last reached milestone when there is no next one', () => {
    render(Milestones, { milestones: { total: 120000, reached, next: null } });
    expect(bar()).toHaveAttribute('aria-valuemax', '1000');
    expect(bar()).toHaveAttribute('aria-valuenow', '1000');
    expect(fill()).toBe('100%');
    expect(marks()).toEqual(['50%', '100%']);
    expect(screen.queryByText(/to go/)).toBeNull();
  });

  it('uses the singular for the last listen before a milestone', () => {
    render(Milestones, { milestones: { total: 999, reached: [], next: { count: 1000, remaining: 1 } } });
    expect(screen.getByText('1 listen to go')).toBeInTheDocument();
  });

  it('shows only the bar and the countdown before the first milestone', () => {
    const { container } = render(Milestones, {
      milestones: { total: 12, reached: [], next: { count: 1000, remaining: 988 } }
    });
    expect(bar()).toHaveAttribute('aria-valuenow', '12');
    expect(marks()).toEqual([]);
    expect(screen.getByText('988 listens to go')).toBeInTheDocument();
    expect(container.querySelector('.latest, details')).toBeNull();
  });

  it('offers no earlier milestones when there is only one', () => {
    const { container } = render(Milestones, {
      milestones: { total: 700, reached: [reached[0]], next: { count: 1000, remaining: 300 } }
    });
    expect(container.querySelector('.latest')).not.toBeNull();
    expect(container.querySelector('details')).toBeNull();
  });
});
