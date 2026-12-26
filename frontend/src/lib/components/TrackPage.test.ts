import { screen, within } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import { refreshNow } from '#lib/stores/now.ts';
import { range } from '#lib/stores/range.ts';
import { sharedScope } from '#lib/stores/sharedRange.ts';
import { block, DAYS, detailPageKit, heading, HOURS } from '#lib/test/detailPage.ts';

vi.mock('$app/state', () => import('#lib/test/pageState.ts'));

import TrackPage from './TrackPage.svelte';

const play = (played_at: string) => ({ track: 'Aerodynamic', artist: 'Daft Punk', album: 'Discovery', played_at });
const TWO_ALBUMS = [
  { album: 'Discovery', listens: 1200, image_url: null }, { album: 'Alive 2007', listens: 34, image_url: null }
];
const { show, setup, describeCommon, vertices } = detailPageKit({
  Page: TrackPage,
  kind: 'track',
  name: 'Aerodynamic',
  bodies: (name, detail) => ({
    track: {
      artist: 'Daft Punk', track: name, album: 'Discovery', listens: 1234, seconds: 7200, image_url: null,
      first_listen: '2019-03-01T12:00:00Z', last_listen: '2026-11-06T12:00:00Z',
      duration_sec: 207, loved: true, albums: TWO_ALBUMS, hours: HOURS, weekdays: DAYS, ...detail
    },
    'metrics-over-time': [],
    recent: [play('2026-11-05T10:00:00Z')]
  })
});

describe('TrackPage', () => {
  setup();

  it('opens with the head', async () => {
    const { one } = await show();
    expect(heading()).toHaveTextContent(/^Aerodynamic$/);
    expect(one('.sentence')).toHaveTextContent(/^1,234 plays, 2h 0m listened\.$/);
    expect(screen.getByText('first heard 1 Mar 2019 · last heard 6 Nov 2026')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open “Daft Punk Aerodynamic” on Spotify' })).toBeInTheDocument();
  });

  it('keeps its facts and links', async () => {
    const { one } = await show();
    const facts = within(one('.facts')!);
    expect(one('.facts')).toHaveTextContent(/^Daft Punk · Discovery · 3:27 · Loved$/);
    expect(facts.getByRole('link', { name: 'Daft Punk' })).toHaveAttribute('href', '/artist?artist=Daft+Punk');
    expect(facts.getByRole('link', { name: 'Discovery' }))
      .toHaveAttribute('href', '/album?artist=Daft+Punk&album=Discovery');
  });

  it('names only the facts that are known', async () => {
    const { one } = await show({ album: null, duration_sec: null, loved: false, albums: [] });
    expect(one('.facts')).toHaveTextContent(/^Daft Punk$/);
  });

  it('lists the albums when there is more than one', async () => {
    const { unmount } = await show();
    const rows = block('Appears on').getAllByRole('listitem');
    expect(rows.map((row) => row.textContent!.trim().replace(/\s+/g, ' '))).toEqual(['Discovery 1,200', 'Alive 2007 34']);
    expect(block('Appears on').getByRole('link', { name: 'Alive 2007' }))
      .toHaveAttribute('href', '/album?artist=Daft+Punk&album=Alive+2007');
    unmount();
    await show({ albums: TWO_ALBUMS.slice(0, 1) });
    expect(screen.queryByRole('heading', { name: 'Appears on' })).toBeNull();
  });

  it('shows twenty recent plays with date and time', async () => {
    const plays = Array.from({ length: 20 }, (_, i) => play(`2026-11-${String(28 - i)}T10:05:00Z`));
    const { calls } = await show({}, { recent: [...plays.slice(0, 19), play('2024-02-03T04:05:00Z')] });
    expect(block('Recent').getAllByRole('listitem')).toHaveLength(20);
    expect(block('Recent').getByRole('link', { name: 'Aerodynamic by Daft Punk, 28 Nov, 10:05' })).toBeInTheDocument();
    expect(block('Recent').getByRole('link', { name: 'Aerodynamic by Daft Punk, 3 Feb 2024, 04:05' })).toBeInTheDocument();
    expect(block('Recent').queryByRole('link', { name: /View all/ })).toBeNull();
    expect(calls.find((c) => c.startsWith('/stats/recent?'))).toContain('limit=20');
  });

  it('shows the rhythm only with timing data', async () => {
    const { unmount } = await show();
    expect(screen.getByRole('heading', { name: 'Rhythm' })).toBeInTheDocument();
    unmount();
    await show({ hours: undefined, weekdays: undefined });
    expect(screen.queryByRole('heading', { name: 'Rhythm' })).toBeNull();
  });

  it('draws a range of one day from the clock', async () => {
    range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-20' });
    const { one } = await show();
    expect(vertices(one('path.front'))).toBe(24);
  });

  it('says so without plays in the range, and names the albums without counts of other days', async () => {
    const none = { listens: 0, seconds: 0, hours: HOURS.map(() => 0), weekdays: DAYS.map(() => 0) };
    const { one, unmount } = await show(none, { recent: [] });
    expect(one('.sentence')).toHaveTextContent(/^No plays in this range\.$/);
    expect(one('path.front')).toBeInTheDocument();
    expect(screen.getByText(/^first heard/)).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 2 })).toHaveLength(1);
    const rows = block('Appears on').getAllByRole('listitem');
    expect(rows.map((row) => row.textContent!.trim())).toEqual(['Discovery', 'Alive 2007']);
    unmount();
    const { one: alone } = await show({ ...none, albums: TWO_ALBUMS.slice(0, 1) }, { recent: [] });
    expect(alone('.page-body')).toBeNull();
  });

  it('names the albums without counts when no play in the range names one', async () => {
    const bare = { ...play('2026-11-05T10:00:00Z'), album: null };
    await show(
      { listens: 5, albums: [{ ...TWO_ALBUMS[0], listens: 2 }, { ...TWO_ALBUMS[1], listens: 1 }] },
      { recent: Array.from({ length: 5 }, () => bare) }
    );
    expect(block('Appears on').getAllByRole('listitem').map((row) => row.textContent!.trim()))
      .toEqual(['Discovery', 'Alive 2007']);
  });

  it('counts the albums when one of the recent plays names one', async () => {
    const named = play('2026-11-05T10:00:00Z');
    await show({}, { recent: [{ ...named, album: null }, named] });
    expect(block('Appears on').getAllByRole('listitem').map((row) => row.textContent!.trim().replace(/\s+/g, ' ')))
      .toEqual(['Discovery 1,200', 'Alive 2007 34']);
  });

  it("leaves out the year that it is in the owner's timezone", async () => {
    vi.setSystemTime(new Date('2026-12-31T12:00:00Z'));
    refreshNow();
    sharedScope.set({ span: { from: '2026-01-01', to: '2027-01-01' }, tz: 'Pacific/Auckland' });
    await show({}, { recent: [play('2027-01-01T00:30:00+13:00'), play('2026-12-31T23:30:00+13:00')] }, 'tok');
    expect(block('Recent').getByRole('link', { name: /, 1 Jan, 00:30$/ })).toBeInTheDocument();
    expect(block('Recent').getByRole('link', { name: /, 31 Dec 2026, 23:30$/ })).toBeInTheDocument();
  });

  it("shows the owner's local dates in a share", async () => {
    const late = '2024-11-08T00:30:00+01:00';
    await show({ first_listen: late, last_listen: late }, { recent: [play(late)] }, 'tok');
    expect(screen.getByText('first heard 8 Nov 2024 · last heard 8 Nov 2024')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Aerodynamic by Daft Punk, 8 Nov 2024, 00:30' })).toBeInTheDocument();
  });

  describeCommon();
});
