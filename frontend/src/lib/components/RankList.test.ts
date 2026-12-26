import { fireEvent, render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, it, expect, vi } from 'vitest';
import { formatDuration } from '#lib/format.ts';
import { PLATFORMS } from '#lib/platforms.ts';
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

  it('has no heading without a title', () => {
    render(RankList, { items });
    expect(screen.queryByRole('heading')).toBeNull();
    expect(screen.getAllByRole('listitem')).toHaveLength(5);
  });

  it('says so when there is nothing to rank', () => {
    render(RankList, { title: 'Top artists', items: [] });
    expect(screen.getByText('No data yet.')).toBeInTheDocument();
    expect(screen.queryByRole('list')).toBeNull();
  });

  it('formats values with the given function', () => {
    const { container } = render(RankList, {
      title: 'Top artists',
      items: [{ label: 'A', count: 7200 }, { label: 'B', count: 3600 }],
      formatValue: formatDuration
    });
    expect(screen.getByText('2h 0m')).toBeInTheDocument();
    expect(screen.getByText('1h 0m')).toBeInTheDocument();
    expect(widths(container)).toEqual(['100%', '50%']);
  });

  it('keeps the rank and the scale of a longer list', () => {
    const { container } = render(RankList, {
      title: 'Top albums', max: 40, items: [{ label: 'B', count: 20, rank: 2 }, { label: 'C', count: 10, rank: 3 }]
    });
    expect([...container.querySelectorAll('.rank')].map((r) => r.textContent)).toEqual(['2', '3']);
    expect(widths(container)).toEqual(['50%', '25%']);
  });

  it('scales to the highest value wherever it stands', () => {
    const { container } = render(RankList, {
      title: 'Top albums', items: [{ label: 'B', count: 10 }, { label: 'A', count: 40 }]
    });
    expect(widths(container)).toEqual(['25%', '100%']);
  });

  describe('with a limit', () => {
    const many = (n: number) => Array.from({ length: n }, (_, i) => ({ label: `Name ${i}`, count: 100 - i }));
    const rows = () => screen.getAllByRole('listitem');

    it('shows the rest behind show all', async () => {
      render(RankList, { title: 'Top tracks', items: many(25), limit: 10 });
      expect(rows()).toHaveLength(10);
      await fireEvent.click(screen.getByRole('button', { name: 'show all (25)', expanded: false }));
      expect(rows()).toHaveLength(25);
      await fireEvent.click(screen.getByRole('button', { name: 'show less', expanded: true }));
      expect(rows()).toHaveLength(10);
    });

    it('needs no button when all rows fit', () => {
      render(RankList, { title: 'Top tracks', items: many(10), limit: 10 });
      expect(rows()).toHaveLength(10);
      expect(screen.queryByRole('button')).toBeNull();
    });

    it('starts short again with a new list', async () => {
      const { rerender } = render(RankList, { title: 'Top tracks', items: many(25), limit: 10 });
      await fireEvent.click(screen.getByRole('button', { name: 'show all (25)' }));
      await rerender({ items: many(30) });
      expect(rows()).toHaveLength(10);
      expect(screen.getByRole('button', { name: 'show all (30)' })).toBeInTheDocument();
    });
  });
});

describe('the platform links of RankList', () => {
  const songs = [
    { label: 'Nightcall', count: 9, query: 'Kavinsky Nightcall', href: '/track?t=1' },
    { label: 'Sunset', count: 4, query: 'The Midnight Sunset', href: '/track?t=2' }
  ];
  const spotify = () => screen.queryAllByRole('link', { name: /on spotify/i });
  const row = (name: string) => screen.getByText(name).closest('li')!;

  it('are off by default', () => {
    render(RankList, { title: 'Top tracks', items: songs });
    expect(screen.getAllByRole('link')).toHaveLength(2);
  });

  it('are always there without hover, for rows with a query', () => {
    render(RankList, { title: 'Top tracks', items: [...songs, { label: 'Loose', count: 1 }], platforms: true });
    expect(spotify().map((a) => a.getAttribute('href'))).toEqual([
      'https://open.spotify.com/search/Kavinsky%20Nightcall',
      'https://open.spotify.com/search/The%20Midnight%20Sunset'
    ]);
    expect(row('Loose').querySelector('a')).toBeNull();
  });

  describe('on a device that can hover', () => {
    beforeEach(() => {
      vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(hover: hover)' }));
    });
    afterEach(() => vi.unstubAllGlobals());

    it('come with the pointer and go with it', async () => {
      render(RankList, { title: 'Top tracks', items: songs, platforms: true });
      expect(spotify()).toHaveLength(0);
      await fireEvent.pointerEnter(row('Sunset'));
      expect(spotify()).toHaveLength(1);
      expect(spotify()[0]).toHaveAccessibleName('Open “The Midnight Sunset” on Spotify');
      await fireEvent.pointerLeave(row('Sunset'));
      expect(spotify()).toHaveLength(0);
    });

    it('show while the focus is in the row, so the keyboard reaches them', async () => {
      const user = userEvent.setup();
      render(RankList, { title: 'Top tracks', items: songs, platforms: true });
      await user.tab();
      expect(screen.getByRole('link', { name: 'Nightcall' })).toHaveFocus();
      expect(spotify()).toHaveLength(1);
      await user.tab();
      expect(spotify()[0]).toHaveFocus();
      for (let i = 0; i < PLATFORMS.length; i++) await user.tab();
      expect(screen.getByRole('link', { name: 'Sunset' })).toHaveFocus();
      expect(spotify()).toHaveLength(1);
      expect(spotify()[0]).toHaveAccessibleName('Open “The Midnight Sunset” on Spotify');
    });

    describe('in a column of', () => {
      const inColumn = (width: number) => {
        vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width);
        return render(RankList, { title: 'Top tracks', items: songs, platforms: true });
      };
      afterEach(() => vi.restoreAllMocks());

      it('500 px are always there, and the pointer changes nothing', async () => {
        const { container } = inColumn(500);
        expect(spotify()).toHaveLength(2);
        const before = container.innerHTML;
        await fireEvent.pointerEnter(row('Sunset'));
        expect(container.innerHTML).toBe(before);
      });

      it('501 px wait for the pointer', async () => {
        inColumn(501);
        expect(spotify()).toHaveLength(0);
        await fireEvent.pointerEnter(row('Sunset'));
        expect(spotify()).toHaveLength(1);
      });
    });

    it('stay on a row without a link, which has nothing else to focus', () => {
      render(RankList, { title: 'Top tracks', items: [{ label: 'Loose', count: 1, query: 'Loose' }], platforms: true });
      expect(spotify()).toHaveLength(1);
    });
  });
});
