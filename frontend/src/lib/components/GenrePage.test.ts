import { screen } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import { range } from '#lib/stores/range.ts';
import { block, detailPageKit, heading } from '#lib/test/detailPage.ts';

vi.mock('$app/state', () => import('#lib/test/pageState.ts'));

import GenrePage from './GenrePage.svelte';

const { show, setup, describeCommon } = detailPageKit({
  Page: GenrePage,
  kind: 'genre',
  name: 'french house',
  bodies: (name, detail) => ({
    genre: { genre: name, listens: 1234, seconds: 7200, artists: 23, ...detail },
    'metrics-over-time': [],
    'top-artists': [
      { artist: 'Daft Punk', count: 900, image_url: 'https://img/1.jpg' },
      { artist: 'Justice', count: 334, image_url: null }
    ]
  })
});

describe('GenrePage', () => {
  setup();

  it('opens with the head', async () => {
    const { one } = await show();
    expect(heading()).toHaveTextContent(/^french house$/);
    expect(one('.sentence')).toHaveTextContent(/^1,234 plays, 2h 0m listened\. 23 artists\.$/);
    expect(one('.page-head .image')).toBeNull();
    expect(one('.page-head a')).toBeNull();
    expect(screen.queryByText(/first heard/)).toBeNull();
  });

  it('lists every artist with a cover, links and platforms', async () => {
    const artists = Array.from({ length: 100 }, (_, i) => (
      { artist: `Artist ${i + 1}`, count: 200 - i, image_url: `https://img/${i}.jpg` }
    ));
    const { container, calls } = await show({ artists: 100 }, { 'top-artists': artists });
    expect(block('Top artists').getAllByRole('listitem')).toHaveLength(100);
    const covers = [...container.querySelectorAll('.page-body img')];
    expect(covers).toHaveLength(100);
    for (const cover of covers) expect(cover).toHaveAttribute('width', '44');
    expect(block('Top artists').getByRole('link', { name: 'Artist 100' }))
      .toHaveAttribute('href', '/artist?artist=Artist+100');
    expect(block('Top artists').getByRole('link', { name: 'Open “Artist 100” on Spotify' })).toBeInTheDocument();
    expect(calls.find((c) => c.startsWith('/stats/top-artists?'))).toContain('limit=100');
  });

  it('has no ridge for a range of one day, for which the API has no hours', async () => {
    range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-20' });
    const { one } = await show();
    expect(one('.ridge')).toBeNull();
    expect(one('.page-head')!.style.height).toBe('372px');
  });

  it('says so without plays in the range and shows no empty blocks', async () => {
    const { one } = await show({ listens: 0, seconds: 0, artists: 0 }, { 'top-artists': [] });
    expect(one('.sentence')).toHaveTextContent(/^No plays in this range\.$/);
    expect(one('path.front')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { level: 2 })).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
  });

  describeCommon();
});
