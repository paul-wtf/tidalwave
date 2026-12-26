import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect } from 'vitest';
import TasteEvolution from './TasteEvolution.svelte';

const periods = ['2026-09-01', '2026-10-01'];
const evolution = {
  bucket: 'month' as const,
  genres: { periods, series: [{ name: 'synthwave', values: [10, 20] }] },
  decades: { periods, series: [{ name: '2010s', values: [10, 20] }] }
};

describe('TasteEvolution', () => {
  it('is a block without a card', () => {
    const { container } = render(TasteEvolution, { evolution });
    expect(container.querySelector('section')).not.toHaveClass('glass');
    expect(screen.getByRole('heading', { level: 3, name: 'Taste over time' })).toBeInTheDocument();
  });

  it('names the active button of both switches', async () => {
    render(TasteEvolution, { evolution, onBucketChange: () => {} });
    const pressed = () => screen.getAllByRole('button', { pressed: true }).map((b) => b.textContent?.trim());
    expect(pressed()).toEqual(['Genres', 'Monthly']);
    expect(screen.getAllByRole('button', { pressed: false })).toHaveLength(2);
    await userEvent.click(screen.getByRole('button', { name: 'Decades' }));
    expect(pressed()).toEqual(['Decades', 'Monthly']);
  });
});
