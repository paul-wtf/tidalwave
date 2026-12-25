import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import Rhythm from './Rhythm.svelte';

const days = [3, 2, 4, 1, 6, 30, 8];
const hours = [4, 2, 1, 0, 0, 0, 1, 3, 8, 14, 19, 22, 18, 16, 15, 17, 24, 31, 45, 58, 66, 52, 38, 21];

const facts = (container: HTMLElement) =>
  Array.from(container.querySelectorAll('.facts > span'), (f) => f.textContent!.replace(/\s+/g, ' ').trim());

describe('Rhythm', () => {
  it('states the peak hour, the busiest weekday and the quietest three hours', () => {
    const { container } = render(Rhythm, { hours, days });
    expect(facts(container)).toEqual(['Peak hour 8 pm', 'Busiest weekday Saturday', 'Quietest 3 am – 6 am']);
  });

  it('wraps the quietest stretch over midnight', () => {
    const late = new Array(24).fill(5);
    late[23] = late[0] = late[1] = 0;
    const { container } = render(Rhythm, { hours: late, days });
    expect(facts(container)).toContain('Quietest 11 pm – 2 am');
  });

  it('shows no facts without listens', () => {
    const { container } = render(Rhythm, { hours: new Array(24).fill(0), days: new Array(7).fill(0) });
    expect(facts(container)).toEqual([]);
    expect(container.querySelector('.facts')).toBeNull();
  });

  it('shows clock and weekdays without cards, under one heading', () => {
    const { container } = render(Rhythm, { hours, days, tz: 'Europe/Berlin' });
    expect(screen.getByRole('heading', { level: 2, name: 'Rhythm' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Listens by hour of day on a 24-hour dial' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Listens by weekday' })).toBeInTheDocument();
    expect(screen.getByText('By hour (Europe/Berlin)')).toBeInTheDocument();
    expect(screen.getByText('By weekday')).toBeInTheDocument();
    expect(container.querySelector('.glass')).toBeNull();
  });

  it('says local time in share views', () => {
    render(Rhythm, { hours, days, tz: null });
    expect(screen.getByText('By hour (local time)')).toBeInTheDocument();
  });
});
