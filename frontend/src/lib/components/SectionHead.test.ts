import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import SectionHead from './SectionHead.svelte';

describe('SectionHead', () => {
  it('shows the title as a heading of level 2', () => {
    render(SectionHead, { title: 'Top albums' });
    expect(screen.getByRole('heading', { level: 2, name: 'Top albums' })).toBeInTheDocument();
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('links to the full list beside the heading when href is set', () => {
    render(SectionHead, { title: 'Top albums', href: '/albums' });
    const link = screen.getByRole('link', { name: 'View all →' });
    expect(link).toHaveAttribute('href', '/albums');
    expect(screen.getByRole('heading').contains(link)).toBe(false);
  });
});
