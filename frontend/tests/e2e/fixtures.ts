import type { Page } from '@playwright/test';
import { addDays, localDate } from '../../src/lib/days.ts';

const DAY = 86_400_000;
const TZ = 'Europe/Berlin';
/** The local day of the signed-in user and of the share, `days` ago. */
export const dayAgo = (days: number) => addDays(localDate(new Date(), TZ), -days);
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);
const ago = (days: number) => new Date(Date.now() - days * DAY).toISOString();
const clock = [4, 2, 1, 0, 0, 0, 1, 3, 8, 14, 19, 22, 18, 16, 15, 17, 24, 31, 45, 58, 66, 52, 38, 21];

const run = (album: string, artist: string, daysAgo: number, tracks: number, seconds: number) => ({
  artist, album, tracks, listens: tracks, seconds, image_url: null, started_at: ago(daysAgo)
});

export const insights: Record<string, unknown> = {
  'on-this-day': [],
  records: {
    longest_streak: { days: 41, start: '2026-03-02', end: '2026-04-11' },
    current_streak: { days: 12, start: iso(Date.now() - 11 * DAY) },
    busiest_day: { date: '2026-08-14', listens: 143 },
    longest_session: { start: '2026-08-14T18:02:00+02:00', listens: 61, seconds: 13400 }
  },
  milestones: { total: 1237, reached: [], next: { count: 2500, remaining: 1263 } },
  heatmap: {
    start: iso(Date.now() - 364 * DAY),
    end: iso(Date.now()),
    days: Array.from({ length: 365 }, (_, i) => ({
      date: iso(Date.now() - (364 - i) * DAY), listens: (i * 37) % 23
    })).filter((d) => d.listens > 3)
  },
  'hour-weekday': Array.from({ length: 7 }, (_, d) => clock.map((c) => Math.round(c * (d >= 4 ? 1.6 : 1) / 4))),
  discoveries: { new_artists: [], new_tracks_count: 0, new_tracks: [], rediscoveries: [] },
  genres: { genres: [{ genre: 'post-rock', listens: 120, artists: 3 }], artists: 10, tagged_artists: 8 },
  decades: { decades: [{ decade: 1990, listens: 40 }, { decade: 2010, listens: 120 }], known: 160, unknown: 12 },
  'taste-evolution': {
    bucket: 'month',
    genres: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: 'post-rock', values: [40, 80] }] },
    decades: { periods: ['2026-09-01', '2026-10-01'], series: [{ name: '2010s', values: [40, 80] }] }
  },
  habits: {
    session_count: 12,
    avg_session_minutes: 34.5,
    avg_session_tracks: 8.2,
    top_openers: [{ track: 'Storm', artist: 'Godspeed You! Black Emperor', count: 4 }],
    repeat_streaks: [{ track: 'Nightcall', artist: 'Kavinsky', count: 3, started_at: ago(5) }],
    monthly_discovery: [{ month: '2026-10', new_listens: 20, total_listens: 100, rate: 0.2 }]
  },
  'album-runs': {
    total: 3,
    runs: [
      run('The Stranger (30th Anniversary Legacy Edition)', 'Billy Joel', 2, 12, 3020),
      run('Lift Your Skinny Fists Like Antennas to Heaven', 'Godspeed You! Black Emperor', 9, 14, 5460),
      run('Discovery', 'Daft Punk', 30, 14, 0)
    ]
  }
};

const totals = {
  total_listens: 1284, distinct_artists: 143, distinct_tracks: 602, distinct_albums: 211,
  total_seconds: 291_600, unknown_duration_listens: 0
};

export const overview: Record<string, unknown> = {
  summary: { ...totals, previous: { ...totals, total_listens: 1200, total_seconds: 300_000 } },
  'metrics-over-time': Array.from({ length: 30 }, (_, i) => ({
    period: `${dayAgo(29 - i)}T00:00:00`, listens: 20 + ((i * 37) % 60), artists: 5 + ((i * 7) % 11),
    albums: 4, seconds: 5000 + ((i * 911) % 9000)
  })),
  'top-artists': ['Daft Punk', 'Kavinsky', 'Angus & Julia Stone', 'Billy Joel', 'Godspeed You! Black Emperor']
    .map((artist, i) => ({ artist, count: 200 - i * 31, image_url: null })),
  'top-tracks': [['Aerodynamic', 'Daft Punk'], ['Nightcall', 'Kavinsky'], ['Big Jet Plane', 'Angus & Julia Stone'], ['Vienna', 'Billy Joel'], ['Storm', 'Godspeed You! Black Emperor']]
    .map(([track, artist], i) => ({ track, artist, count: 60 - i * 9, image_url: null })),
  'top-albums': [['Discovery', 'Daft Punk'], ['OutRun', 'Kavinsky'], ['Down the Way', 'Angus & Julia Stone'], ['The Stranger', 'Billy Joel'], ['Lift Your Skinny Fists Like Antennas to Heaven', 'Godspeed You! Black Emperor']]
    .map(([album, artist], i) => ({ album, artist, count: 90 - i * 13, image_url: null })),
  clock,
  weekday: [120, 131, 128, 140, 190, 301, 274],
  recent: Array.from({ length: 12 }, (_, i) => ({
    id: i + 1, track: `Track ${i + 1}`, artist: 'Daft Punk', album: 'Discovery',
    played_at: new Date(Date.now() - (i + 1) * 9 * 60_000).toISOString(), image_url: null
  })),
  sources: { imported: 0, imported_before_live: 0, first_live: null, sources: [] },
  'now-playing': null
};

async function answer(page: Page, base: string, bodies: Record<string, unknown>) {
  for (const [path, body] of Object.entries(bodies)) {
    await page.route(new RegExp(`/${base}/${path}(\\?|$)`), (r) => r.fulfill({ json: body }));
  }
}

async function notFound(page: Page) {
  await page.route(/\/(auth|stats|shares|shared|comparisons|merges|imports)(\/|\?|$)/, (r) =>
    r.fulfill({ status: 404, json: { detail: 'Not Found' } })
  );
}

const dailyHistory = (days: number) =>
  Array.from({ length: days }, (_, i) => ({
    period: `${dayAgo(days - 1 - i)}T00:00:00`, count: 15 + ((i * 29) % 41)
  }));

export async function withHistory(page: Page, days = 400) {
  await answer(page, 'stats', { history: dailyHistory(days) });
}

export async function signedIn(page: Page, { theme = 'mocha', username = 'paul', admin = false } = {}) {
  await page.addInitScript((t) => localStorage.setItem('tw-theme', t), theme);
  await notFound(page);
  await answer(page, 'auth', {
    me: { username, is_admin: admin, timezone: TZ, tidal_user_id: '1', weekly_report_webhook: null }
  });
  await withHistory(page);
}

export async function shared(page: Page, token: string) {
  await notFound(page);
  await answer(page, `shared/${token}`, {
    ...overview,
    scope: { floor: null, ceiling: null, tz: TZ },
    years: [{ year: 2025, listens: 9000 }],
    history: dailyHistory(400)
  });
}

export async function withOverview(page: Page) {
  await answer(page, 'stats', overview);
}

export async function withInsights(page: Page, over: Record<string, unknown> = {}) {
  await answer(page, 'stats', { ...insights, ...over });
}
