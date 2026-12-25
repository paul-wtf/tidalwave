import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import RankList from './RankList.svelte';

const items = [40, 20, 10, 5, 1].map((count, i) => ({
  label: `Name ${i + 1}`,
  count,
  href: `/artist?artist=Name+${i + 1}`,
  image: `https://img/${i + 1}.jpg`
}));

const widths = (container: HTMLElement) =>
  Array.from(container.querySelectorAll<HTMLElement>('.fill')).map((f) => f.style.width);

describe('RankList', () => {
  it('shows rank, name and count, and links each row', () => {
    render(RankList, { title: 'Top artists', items });
    expect(screen.getByRole('heading', { level: 2, name: 'Top artists' })).toBeInTheDocument();
    const rows = screen.getAllByRole('listitem');
    expect(rows).toHaveLength(5);
    expect(rows.map((r) => r.textContent!.replace(/\s+/g, ' ').trim())).toEqual([
      '1 Name 1 40', '2 Name 2 20', '3 Name 3 10', '4 Name 4 5', '5 Name 5 1'
    ]);
    for (const item of items) {
      expect(screen.getByRole('link', { name: item.label })).toHaveAttribute('href', item.href);
    }
  });

  it('scales the bars to the first item', () => {
    const { container } = render(RankList, { title: 'Top artists', items });
    expect(widths(container)).toEqual(['100%', '50%', '25%', '12.5%', '2.5%']);
  });

  it('draws empty bars when the first item counts nothing', () => {
    const { container } = render(RankList, {
      title: 'Top artists',
      items: [{ label: 'A', count: 0 }, { label: 'B', count: 0 }]
    });
    expect(widths(container)).toEqual(['0%', '0%']);
  });

  it('uses the given cover size', () => {
    const { container } = render(RankList, { title: 'Top tracks', items, cover: 44 });
    const covers = Array.from(container.querySelectorAll('img'));
    expect(covers).toHaveLength(5);
    for (const c of covers) expect(c).toHaveAttribute('width', '44');
  });

  it('uses 30 px covers by default', () => {
    const { container } = render(RankList, { title: 'Top tracks', items });
    expect(container.querySelector('img')).toHaveAttribute('width', '30');
  });

  it('links the title when href is set', () => {
    const { unmount } = render(RankList, { title: 'Top artists', items, href: '/artists' });
    expect(screen.getByRole('link', { name: 'View all →' })).toHaveAttribute('href', '/artists');
    unmount();
    render(RankList, { title: 'Top artists', items });
    expect(screen.queryByRole('link', { name: 'View all →' })).toBeNull();
  });

  it('says so when there is nothing to rank', () => {
    render(RankList, { title: 'Top artists', items: [] });
    expect(screen.getByText('No data yet.')).toBeInTheDocument();
    expect(screen.queryByRole('list')).toBeNull();
  });
});
