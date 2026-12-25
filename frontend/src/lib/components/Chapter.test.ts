import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import Chapter from './Chapter.svelte';

describe('Chapter', () => {
  it('is a region with the given id, named by its heading, with the subtitle beside it', () => {
    render(Chapter, { id: 'time', title: 'Time', subtitle: 'when you listen' });
    const region = screen.getByRole('region', { name: 'Time' });
    expect(region).toHaveAttribute('id', 'time');
    expect(region).toHaveAttribute(
      'aria-labelledby', screen.getByRole('heading', { level: 2, name: 'Time' }).id
    );
    expect(region).toHaveTextContent('when you listen');
  });
});
