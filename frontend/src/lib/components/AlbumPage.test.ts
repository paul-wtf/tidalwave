import { screen, waitFor } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import { block, DAYS, detailPageKit, heading, HOURS } from '#lib/test/detailPage.ts';
import { setUrl } from '#lib/test/pageState.ts';

vi.mock('$app/state', () => import('#lib/test/pageState.ts'));

import AlbumPage from './AlbumPage.svelte';

const RUN = {
  artist: 'Daft Punk', album: 'Discovery', started_at: '2026-11-05T10:00:00Z',
  tracks: 14, listens: 14, seconds: 3660, image_url: null
};
const { show, setup, describeCommon } = detailPageKit({
  Page: AlbumPage,
  kind: 'album',
  name: 'Discovery',
  bodies: (name, detail) => ({
    album: {
      artist: 'Daft Punk', album: name, listens: 1234, seconds: 7200, image_url: null, year: 2001, track_count: 12,
      first_listen: '2019-03-01T12:00:00Z', last_listen: '2026-11-06T12:00:00Z',
      hours: HOURS, weekdays: DAYS, ...detail
    },
    'metrics-over-time': [],
    'top-tracks': [
      { track: 'Aerodynamic', artist: 'Daft Punk', count: 6 }, { track: 'Voyager', artist: 'Daft Punk', count: 3 }
    ],
    'album-runs': { total: 3, runs: [RUN] }
  })
});

describe('AlbumPage', () => {
  setup();

  it('opens with the head', async () => {
    const { one } = await show();
    expect(heading()).toHaveTextContent(/^Discovery$/);
    expect(one('.sentence')).toHaveTextContent(/^1,234 plays, 2h 0m listened\.$/);
    expect(screen.getByText('first heard 1 Mar 2019 · last heard 6 Nov 2026')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open “Daft Punk Discovery” on Spotify' })).toBeInTheDocument();
  });

  it('keeps its facts and links', async () => {
    const { one } = await show();
    expect(one('.facts')).toHaveTextContent(/^Daft Punk · 2001 · 12 tracks$/);
    expect(screen.getByRole('link', { name: 'Daft Punk' })).toHaveAttribute('href', '/artist?artist=Daft+Punk');
  });

  it('names only the facts that are known', async () => {
    const { one } = await show({ year: null, track_count: null });
    expect(one('.facts')).toHaveTextContent(/^Daft Punk$/);
  });

  it('counts a single track', async () => {
    const { one } = await show({ track_count: 1 });
    expect(one('.facts')).toHaveTextContent(/ · 1 track$/);
  });

  it('lists every track by its title, with links', async () => {
    const tracks = Array.from({ length: 30 }, (_, i) => ({ track: `Part ${i + 1}`, artist: 'Daft Punk', count: 40 - i }));
    const { calls } = await show({}, { 'top-tracks': tracks });
    expect(block('Tracks').getAllByRole('listitem')).toHaveLength(30);
    expect(block('Tracks').getByRole('link', { name: 'Part 30' }))
      .toHaveAttribute('href', '/track?artist=Daft+Punk&track=Part+30');
    expect(block('Tracks').getByRole('link', { name: 'Open “Daft Punk Part 30” on Spotify' })).toBeInTheDocument();
    expect(calls.find((c) => c.startsWith('/stats/top-tracks?'))).toContain('limit=100');
  });

  it('says how often the album was played through', async () => {
    await show();
    expect(block('Played through 3 times').getByText('5 Nov 2026, 10:00')).toBeInTheDocument();
    expect(block('Played through 3 times').getByText('14 tracks, 1h 1m')).toBeInTheDocument();
  });

  it('leaves the section out when the album was never played through', async () => {
    await show({}, { 'album-runs': { total: 0, runs: [] } });
    expect(screen.queryByRole('heading', { name: /Played through/ })).toBeNull();
  });

  it('shows the rhythm only with timing data', async () => {
    const { unmount } = await show();
    expect(screen.getByRole('heading', { name: 'Rhythm' })).toBeInTheDocument();
    unmount();
    await show({ hours: undefined, weekdays: undefined });
    expect(screen.queryByRole('heading', { name: 'Rhythm' })).toBeNull();
  });

  it('says so without plays in the range and shows no empty blocks', async () => {
    const { one } = await show(
      { listens: 0, seconds: 0, hours: HOURS.map(() => 0), weekdays: DAYS.map(() => 0) },
      { 'top-tracks': [], 'album-runs': { total: 0, runs: [] } }
    );
    expect(one('.sentence')).toHaveTextContent(/^No plays in this range\.$/);
    expect(one('path.front')).toBeInTheDocument();
    expect(screen.getByText(/^first heard/)).toBeInTheDocument();
    expect(screen.queryByRole('heading', { level: 2 })).toBeNull();
    expect(screen.queryByText('No data yet.')).toBeNull();
  });

  it("shows the owner's local date in a share", async () => {
    const late = '2024-11-08T00:30:00+01:00';
    await show(
      { first_listen: late, last_listen: late },
      { 'album-runs': { total: 1, runs: [{ ...RUN, started_at: late }] } },
      'tok'
    );
    expect(screen.getByText('first heard 8 Nov 2024 · last heard 8 Nov 2024')).toBeInTheDocument();
    expect(screen.getByText('8 Nov 2024, 00:30')).toBeInTheDocument();
  });

  it('loads an album of the same name by another artist', async () => {
    const { calls } = await show();
    setUrl(new URL('http://localhost/album?artist=Other&album=Discovery'));
    await waitFor(() => expect(calls.some((c) => c.startsWith('/stats/album?artist=Other'))).toBe(true));
  });

  describeCommon();
});
