import { render, screen } from '@testing-library/svelte';
import { describe, it, expect, afterEach, vi } from 'vitest';
import AlbumWall from './AlbumWall.svelte';

const albums = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    album: `Album ${i + 1}`,
    artist: `Artist ${i + 1}`,
    count: 100 - i,
    image_url: `https://img/${i + 1}.jpg`
  }));

const styleOf = (el: Element) => el.getAttribute('style') ?? '';
const ranks = () => screen.queryAllByTestId('rank').map((r) => r.textContent);

afterEach(() => vi.unstubAllGlobals());

describe('AlbumWall', () => {
  it('places ten albums on the grid', () => {
    render(AlbumWall, { albums: albums(10) });
    const links = screen.getAllByRole('link');
    expect(links).toHaveLength(10);
    expect(styleOf(links[0])).toContain('grid-area: 1 / 1 / 4 / 4');
    expect(styleOf(links[9])).toContain('grid-area: 4 / 3 / 5 / 4');
    expect(ranks()).toEqual(['1', '2', '3', '4', '5', '6', '7', '8', '9', '10']);
  });

  it('links each tile to its album, with the share prefix', () => {
    render(AlbumWall, { albums: albums(1), base: '/s/tok' });
    expect(screen.getByRole('link')).toHaveAttribute('href', '/s/tok/album?artist=Artist+1&album=Album+1');
  });

  it('keeps the grid with three albums', () => {
    render(AlbumWall, { albums: albums(3) });
    expect(screen.getAllByRole('link')).toHaveLength(3);
    expect(styleOf(screen.getByTestId('wall'))).toContain('grid-template-columns: repeat(6, var(--cell))');
  });

  it('has three columns on phones, and only number 1 is a large tile', () => {
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: query.includes('max-width: 899px') }));
    render(AlbumWall, { albums: albums(10) });
    expect(styleOf(screen.getByTestId('wall'))).toContain('grid-template-columns: repeat(3, var(--cell))');
    const [first, ...others] = screen.getAllByRole('link');
    expect(styleOf(first)).toContain('grid-area: span 2 / span 2');
    expect(first).not.toHaveClass('small');
    for (const tile of others) {
      expect(styleOf(tile)).toContain('grid-area: auto');
      expect(tile).toHaveClass('small');
    }
  });

  it('keeps numbers 2 and 3 large on desktop', () => {
    render(AlbumWall, { albums: albums(4) });
    expect(screen.getAllByRole('link').map((t) => t.classList.contains('small'))).toEqual([false, false, false, true]);
  });

  it('shows at most ten tiles', () => {
    render(AlbumWall, { albums: albums(14) });
    expect(screen.getAllByRole('link')).toHaveLength(10);
  });

  it('shows a placeholder for a missing cover', () => {
    const { container } = render(AlbumWall, { albums: [{ ...albums(1)[0], image_url: null }] });
    expect(container.querySelector('img')).toBeNull();
    expect(screen.getByTestId('cover-placeholder')).toBeInTheDocument();
  });

  it('leaves out listens without an album name', () => {
    const [first, second, third] = albums(3);
    render(AlbumWall, { albums: [first, { ...second, album: null }, third] });
    const links = screen.getAllByRole('link');
    expect(links.map((l) => l.querySelector('b')!.textContent)).toEqual(['Album 1', 'Album 3']);
    expect(ranks()).toEqual(['1', '2']);
    expect(styleOf(links[1])).toContain('grid-area: 1 / 4 / 3 / 6');
  });

  it('fills all ten tiles when an entry without an album name comes before them', () => {
    render(AlbumWall, { albums: [{ ...albums(1)[0], album: null }, ...albums(10)] });
    expect(screen.getAllByRole('link')).toHaveLength(10);
  });

  it('names each tile for assistive technology', () => {
    render(AlbumWall, {
      albums: [
        { album: 'Discovery', artist: 'Daft Punk', count: 1297, image_url: null },
        { album: 'OutRun', artist: 'Kavinsky', count: 1, image_url: null }
      ]
    });
    expect(screen.getByRole('link', { name: `Discovery by Daft Punk, ${(1297).toLocaleString()} plays` })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'OutRun by Kavinsky, 1 play' })).toBeInTheDocument();
  });
});
