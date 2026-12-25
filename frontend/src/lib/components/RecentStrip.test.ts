import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import RecentStrip from './RecentStrip.svelte';
import { formatRelative } from '#lib/format.ts';

const now = new Date('2026-12-25T12:00:00Z');
const items = Array.from({ length: 12 }, (_, i) => ({
  track: `Track ${i + 1}`,
  artist: 'Daft Punk',
  album: 'Discovery',
  played_at: new Date(now.getTime() - (i + 1) * 7 * 60_000).toISOString(),
  image_url: `https://img/${i + 1}.jpg`
}));

describe('RecentStrip', () => {
  it('shows twelve covers with track and relative time', () => {
    const { container } = render(RecentStrip, { items, now });
    expect(container.querySelectorAll('img')).toHaveLength(12);
    for (const item of items) {
      const link = screen.getByRole('link', { name: new RegExp(`^${item.track} `) });
      expect(link).toHaveTextContent(formatRelative(item.played_at, now));
    }
    expect(screen.getByText('7 min ago')).toBeInTheDocument();
  });

  it('shows two listens of the same title at the same time', () => {
    const twins = [
      { ...items[0], id: 1, artist: 'Kavinsky' },
      { ...items[0], id: 2, artist: 'London Grammar' }
    ];
    render(RecentStrip, { items: twins, now });
    expect(screen.getAllByRole('listitem')).toHaveLength(2);
  });

  it('copes with listens that come without an id', () => {
    render(RecentStrip, { items: [items[0], { ...items[0], artist: 'London Grammar' }], now });
    expect(screen.getAllByRole('listitem')).toHaveLength(2);
  });

  it('names track, artist and time in each link', () => {
    render(RecentStrip, { items: items.slice(0, 1), now });
    expect(screen.getByRole('link', { name: 'Track 1 by Daft Punk, 7 min ago' })).toBeInTheDocument();
  });

  it('links each listen to its track, with the share prefix', () => {
    render(RecentStrip, { items: items.slice(0, 1), base: '/s/tok', now });
    expect(screen.getByRole('link', { name: /Track 1/ })).toHaveAttribute(
      'href', '/s/tok/track?artist=Daft+Punk&track=Track+1'
    );
  });

  it('shows no more than twelve listens', () => {
    const more = [...items, { ...items[0], track: 'Track 13' }];
    render(RecentStrip, { items: more, now });
    expect(screen.getAllByRole('listitem')).toHaveLength(12);
  });

  it('links the heading to href', () => {
    render(RecentStrip, { items, href: '/history', now });
    expect(screen.getByRole('heading', { level: 2, name: 'Recent' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'View all →' })).toHaveAttribute('href', '/history');
  });

  it('renders nothing for an empty list', () => {
    const { container } = render(RecentStrip, { items: [], href: '/history', now });
    expect(container.querySelector('section')).toBeNull();
    expect(screen.queryByRole('heading')).toBeNull();
  });
});
