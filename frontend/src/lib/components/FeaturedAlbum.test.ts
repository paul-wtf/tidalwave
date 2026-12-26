import { render, screen } from '@testing-library/svelte';
import { describe, expect, it } from 'vitest';
import FeaturedAlbum from './FeaturedAlbum.svelte';

const album = { album: 'Discovery', artist: 'Daft Punk', count: 297, image_url: 'https://img.test/d.jpg' };

describe('FeaturedAlbum', () => {
  it('is one link to the album with cover, name, artist and plays', () => {
    render(FeaturedAlbum, { album, base: '/s/tok' });
    const link = screen.getByRole('link', { name: 'Discovery by Daft Punk, 297 plays' });
    expect(screen.getAllByRole('link')).toEqual([link]);
    expect(link).toHaveAttribute('href', '/s/tok/album?artist=Daft+Punk&album=Discovery');
    expect(link.querySelector('img')).toHaveAttribute('src', 'https://img.test/d.jpg');
    expect(link.querySelector('img')).toHaveAttribute('width', '236');
    for (const text of ['Discovery', 'Daft Punk', '· 297 plays']) expect(link).toHaveTextContent(text);
  });

  it('wears its rank, number 1 unless told otherwise', () => {
    const { unmount } = render(FeaturedAlbum, { album });
    expect(screen.getByTestId('rank')).toHaveTextContent(/^1$/);
    unmount();
    render(FeaturedAlbum, { album, rank: 2 });
    expect(screen.getByTestId('rank')).toHaveTextContent(/^2$/);
  });

  it('shows a placeholder for a missing cover', () => {
    const { container } = render(FeaturedAlbum, { album: { ...album, image_url: null } });
    expect(container.querySelector('img')).toBeNull();
    expect(screen.getByTestId('cover-placeholder')).toBeInTheDocument();
  });
});
