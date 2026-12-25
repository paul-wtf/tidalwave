import { render, screen } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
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

  it('takes a level, an id, a note and controls', () => {
    const children = createRawSnippet(() => ({ render: () => '<button>Time</button>' }));
    render(SectionHead, { title: 'Genres', level: 3, id: 'genres', note: 'by tag', children });
    const heading = screen.getByRole('heading', { level: 3, name: 'Genres' });
    expect(heading).toHaveAttribute('id', 'genres');
    expect(screen.getByText('by tag')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Time' })).toBeInTheDocument();
  });
});
