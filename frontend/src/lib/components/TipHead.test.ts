import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import TipHead from './TipHead.svelte';

describe('TipHead', () => {
  it('shows the heading, the note and the tip', () => {
    render(TipHead, { title: 'Heatmap', note: 'bright cells', tip: '2026-10-05: 2 listens' });
    expect(screen.getByRole('heading', { level: 3, name: 'Heatmap' })).toBeInTheDocument();
    expect(screen.getByText('bright cells')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('2026-10-05: 2 listens');
  });

  it('has neither note nor tip without them', () => {
    const { container } = render(TipHead, { title: 'Heatmap', tip: null });
    expect(container.querySelector('small')).toBeNull();
    expect(screen.queryByRole('status')).toBeNull();
  });
});
