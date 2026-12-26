import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import Heatmap from './Heatmap.svelte';

const cells = (c: HTMLElement) => Array.from(c.querySelectorAll('rect'));
const byTitle = (c: HTMLElement, text: string) =>
  cells(c).find((r) => r.querySelector('title')?.textContent === text)!;

describe('Heatmap', () => {
  const heatmap = {
    start: '2026-11-02',
    end: '2026-11-12',
    days: [
      { date: '2026-11-03', listens: 1 },
      { date: '2026-11-06', listens: 14 },
      { date: '2026-11-10', listens: 7 }
    ]
  };

  it('draws one cell per day of the window, including empty days', () => {
    const { container } = render(Heatmap, { heatmap });
    expect(cells(container)).toHaveLength(11);
  });

  it('is a block without a card', () => {
    const { container } = render(Heatmap, { heatmap });
    expect(container.querySelector('section')).not.toHaveClass('glass');
    expect(screen.getByRole('heading', { level: 3, name: 'Listening heatmap' })).toBeInTheDocument();
  });

  it('keeps a full year readable by scrolling instead of shrinking', () => {
    const year = { start: '2025-11-07', end: '2026-11-06', days: [] };
    const { container } = render(Heatmap, { heatmap: year });
    const svg = container.querySelector('svg')!;
    const columns = Number(svg.getAttribute('viewBox')!.split(' ')[2]) / 14;
    expect(columns).toBe(53);
    expect(svg.style.minWidth).toBe(`${columns * 14}px`);
  });

  it('scales to the container instead of a fixed pixel width', () => {
    const { container } = render(Heatmap, { heatmap });
    const svg = container.querySelector('svg')!;
    expect(svg.getAttribute('width')).toBe('100%');
    expect(svg.getAttribute('viewBox')).toMatch(/^0 0 \d+ 98$/);
  });

  it('titles each cell with date and count, singular for one listen', () => {
    const { container } = render(Heatmap, { heatmap });
    expect(byTitle(container, '2026-11-06: 14 listens')).toBeTruthy();
    expect(byTitle(container, '2026-11-03: 1 listen')).toBeTruthy();
    expect(byTitle(container, '2026-11-04: 0 listens')).toBeTruthy();
  });

  it('shades the busiest day darkest and empty days lightest', () => {
    const { container } = render(Heatmap, { heatmap });
    const level = (t: string) => Number(byTitle(container, t).getAttribute('data-level'));
    expect(level('2026-11-06: 14 listens')).toBe(4);
    expect(level('2026-11-04: 0 listens')).toBe(0);
    expect(level('2026-11-03: 1 listen')).toBeGreaterThan(0);
    expect(level('2026-11-03: 1 listen')).toBeLessThan(level('2026-11-10: 7 listens'));
    expect(level('2026-11-10: 7 listens')).toBeLessThan(4);
  });

  it('starts a new column on Monday and rows run Monday to Sunday', () => {
    const { container } = render(Heatmap, { heatmap });
    const pos = (t: string) => {
      const r = byTitle(container, t);
      return [Number(r.getAttribute('x')), Number(r.getAttribute('y'))];
    };
    const [monX, monY] = pos('2026-11-02: 0 listens');
    const [sunX, sunY] = pos('2026-11-08: 0 listens');
    const [nextMonX, nextMonY] = pos('2026-11-09: 0 listens');
    expect(sunX).toBe(monX);
    expect(sunY).toBeGreaterThan(monY);
    expect(nextMonX).toBeGreaterThan(monX);
    expect(nextMonY).toBe(monY);
  });

  it('places a window starting mid-week below the top row', () => {
    const { container } = render(Heatmap, {
      heatmap: { start: '2026-11-04', end: '2026-11-09', days: [] }
    });
    const wed = byTitle(container, '2026-11-04: 0 listens');
    const mon = byTitle(container, '2026-11-09: 0 listens');
    expect(Number(wed.getAttribute('y'))).toBeGreaterThan(Number(mon.getAttribute('y')));
  });

  it('sums the window up in text that sits outside the image', () => {
    render(Heatmap, { heatmap });
    const summary = screen.getByText('22 listens on 3 of 11 days · busiest 6 Nov 2026 with 14');
    expect(summary.closest('[role="img"]')).toBeNull();
    expect(screen.getByRole('img')).toHaveAccessibleDescription(summary.textContent!);
  });

  it('says so when the window has no listens', () => {
    render(Heatmap, { heatmap: { start: '2026-11-02', end: '2026-11-08', days: [] } });
    expect(screen.getByText('No listens on any of 7 days')).toBeInTheDocument();
  });

  it('links each day cell to history filtered to that date', () => {
    const { container } = render(Heatmap, { heatmap, base: '/s/tok' });
    const link = container.querySelector('a[href="/s/tok/history?date=2026-11-06"]');
    expect(link).not.toBeNull();
  });

  const year = { start: '2025-12-26', end: '2026-12-25', days: [] };
  const note = 'bright cells lie inside the selected range';

  it('dims the days outside the selection', () => {
    const selection = { from: '2026-11-26', to: '2026-12-24' };
    const { container } = render(Heatmap, { heatmap: year, selection });
    const out = (day: string) => byTitle(container, `${day}: 0 listens`).classList.contains('out');
    expect(out('2026-11-25')).toBe(true);
    expect(out('2026-11-26')).toBe(false);
    expect(out('2026-12-24')).toBe(false);
    expect(out('2026-12-25')).toBe(true);
    expect(screen.getByText(note)).toBeInTheDocument();
  });

  it('dims nothing without a selection', () => {
    const { container } = render(Heatmap, { heatmap: year, selection: null });
    expect(container.querySelector('rect.out')).toBeNull();
    expect(screen.queryByText(note)).toBeNull();
  });
});
