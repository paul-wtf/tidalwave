import type { Locator, Page } from '@playwright/test';
import { addDays, diffDays, localDate } from '../../src/lib/days.ts';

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

const thisYear = Number(dayAgo(0).slice(0, 4));
const memory = (yearsAgo: number, listens: number, tracks: [string, string, number][]) => ({
  year: thisYear - yearsAgo,
  date: `${thisYear - yearsAgo}${dayAgo(0).slice(4)}`,
  listens,
  top_tracks: tracks.map(([track, artist, count]) => ({ track, artist, count }))
});
const reached = (count: number, daysAgo: number, track: string, artist: string) => (
  { count, played_at: ago(daysAgo), track, artist, album: null }
);

export const insights: Record<string, unknown> = {
  'on-this-day': [
    memory(1, 9, [['Teardrop', 'Massive Attack', 4], ['Roads', 'Portishead', 3], ['Eple', 'Röyksopp', 2]]),
    memory(3, 21, [['Dawn Chorus', 'Boards of Canada', 8], ['Destiny', 'Zero 7', 5]])
  ],
  records: {
    longest_streak: { days: 41, start: '2026-03-02', end: '2026-04-11' },
    current_streak: { days: 12, start: iso(Date.now() - 11 * DAY) },
    busiest_day: { date: '2026-08-14', listens: 143 },
    longest_session: { start: '2026-08-14T18:02:00+02:00', listens: 61, seconds: 13400 }
  },
  milestones: {
    total: 1237,
    reached: [reached(500, 290, 'Vienna', 'Billy Joel'), reached(1000, 84, 'Aerodynamic', 'Daft Punk')],
    next: { count: 2500, remaining: 1263 }
  },
  heatmap: {
    start: iso(Date.now() - 364 * DAY),
    end: iso(Date.now()),
    days: Array.from({ length: 365 }, (_, i) => ({
      date: iso(Date.now() - (364 - i) * DAY), listens: (i * 37) % 23
    })).filter((d) => d.listens > 3)
  },
  'hour-weekday': Array.from({ length: 7 }, (_, d) => clock.map((c) => Math.round(c * (d >= 4 ? 1.6 : 1) / 4))),
  discoveries: {
    new_artists: ['Röyksopp', 'Zero 7', 'Boards of Canada', 'Air'].map((artist, i) => (
      { artist, first_listen: ago(3 + i * 5), listens: 12 - i * 2, image_url: null }
    )),
    new_tracks_count: 8,
    new_tracks: ['Eple', 'Sparks', 'Remind Me', 'Poor Leno', 'So Easy', 'In Space', 'Röyksopp’s Night Out', 'She’s So']
      .map((track, i) => ({ track, artist: 'Röyksopp', first_listen: ago(3 + i), listens: 8 - i })),
    rediscoveries: [
      { artist: 'Portishead', previous_listen: ago(420), gap_days: 412, listens: 6 },
      { artist: 'Godspeed You! Black Emperor', previous_listen: ago(230), gap_days: 219, listens: 3 }
    ]
  },
  genres: (asked: URLSearchParams) => ({
    genres: [{
      genre: 'post-rock', listens: 120, artists: 3, ...(asked.get('sort') === 'time' && { seconds: 25200 })
    }],
    artists: 10,
    tagged_artists: 8
  }),
  decades: { decades: [{ decade: 1990, listens: 40 }, { decade: 2010, listens: 120 }], known: 160, unknown: 12 },
  'taste-evolution': (asked: URLSearchParams) => {
    const bucket = asked.get('bucket');
    const periods = bucket === 'year' ? ['2025-01-01', '2026-01-01'] : ['2026-09-01', '2026-10-01'];
    return {
      bucket,
      genres: { periods, series: [{ name: 'post-rock', values: [40, 80] }] },
      decades: { periods, series: [{ name: '2010s', values: [40, 80] }] }
    };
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

const HISTORY_DAYS = 400;

/** Counted back from today and not from the calendar, so that the peak of a range stays in its place. */
const listensOn = (day: string) => {
  const back = diffDays(day, dayAgo(0));
  const n = 2550 - back;
  const busy = [5, 6].includes(back % 7);
  return Math.round(18 + 9 * Math.sin(n / 40) + ((n * 29) % 17) + (busy ? 24 : 0));
};

const BUCKET_START: Record<string, (day: string) => string> = {
  day: (day) => day,
  week: (day) => addDays(day, -((new Date(day).getUTCDay() + 6) % 7)),
  month: (day) => `${day.slice(0, 8)}01`
};

/** Like the API, with explicit bounds, and without the buckets that have no listens. */
function metricsOverTime(query: URLSearchParams) {
  const oldest = dayAgo(HISTORY_DAYS - 1);
  const start = query.get('start') ?? oldest;
  const end = query.get('end') ?? dayAgo(-1);
  const byPeriod = new Map<string, { listens: number; artists: number; albums: number; seconds: number }>();
  for (let day = start < oldest ? oldest : start; day < end && day <= dayAgo(0); day = addDays(day, 1)) {
    const period = `${BUCKET_START[query.get('bucket') ?? 'day'](day)}T00:00:00`;
    const sum = byPeriod.get(period) ?? { listens: 0, artists: 0, albums: 0, seconds: 0 };
    const listens = listensOn(day);
    byPeriod.set(period, {
      listens: sum.listens + listens,
      artists: sum.artists + 5 + (listens % 11),
      albums: sum.albums + 4,
      seconds: sum.seconds + listens * (190 + (listens % 7) * 12)
    });
  }
  return [...byPeriod].map(([period, sums]) => ({ period, ...sums }));
}

const limited = (rows: unknown[]) => (query: URLSearchParams) =>
  rows.slice(0, Number(query.get('limit') ?? rows.length));

/** 70 characters without a space. */
export const LONG = 'Donaudampfschifffahrtselektrizitaetenhauptbetriebswerkbauunterbeamteng';
const TOP = [
  ['Daft Punk', 'Discovery', 'Aerodynamic'],
  ['Kavinsky', 'OutRun', 'Nightcall'],
  ['Angus & Julia Stone', 'Down the Way', 'Big Jet Plane'],
  [LONG, LONG, LONG],
  ['Godspeed You! Black Emperor', 'Lift Your Skinny Fists Like Antennas to Heaven', 'Storm'],
  ['Billy Joel', 'The Stranger', 'Vienna'],
  ['Massive Attack', 'Mezzanine', 'Teardrop'],
  ['Air', 'Moon Safari', 'La femme d’argent'],
  ['Boards of Canada', 'Geogaddi', 'Dawn Chorus'],
  ['Portishead', 'Dummy', 'Roads'],
  ['Röyksopp', 'Melody A.M.', 'Eple'],
  ['Zero 7', 'Simple Things', 'Destiny']
];

const plays = (count: number) => ({ count, seconds: count * 230 });

export const overview: Record<string, unknown> = {
  summary: { ...totals, previous: { ...totals, total_listens: 1200, total_seconds: 300_000 } },
  'metrics-over-time': metricsOverTime,
  'top-artists': limited(TOP.map(([artist], i) => ({ artist, ...plays(200 - i * 15), image_url: null }))),
  'top-tracks': limited(TOP.map(([artist, , track], i) => ({ track, artist, ...plays(60 - i * 4), image_url: null }))),
  'top-albums': limited(TOP.map(([artist, album], i) => ({ album, artist, ...plays(90 - i * 7), image_url: null }))),
  'artist-race': (query: URLSearchParams) => ({
    bucket: 'month',
    periods: ['2026-10-01T00:00:00', '2026-11-01T00:00:00', '2026-12-01T00:00:00'],
    artists: TOP.map(([artist], i) => {
      const { count, seconds } = plays(200 - i * 15);
      const total = query.get('sort') === 'time' ? seconds : count;
      return { artist, image_url: null, totals: [i * 3, Math.round(total / 2), total] };
    })
  }),
  clock,
  weekday: [120, 131, 128, 140, 190, 301, 274],
  recent: limited(Array.from({ length: 12 }, (_, i) => ({
    id: i + 1, track: `Track ${i + 1}`, artist: 'Daft Punk', album: 'Discovery',
    played_at: new Date(Date.now() - (i + 1) * 9 * 60_000).toISOString(), image_url: null
  }))),
  sources: { imported: 0, imported_before_live: 0, first_live: null, sources: [] },
  'now-playing': null
};

/** A body that is a function answers by the query. */
async function answer(page: Page, base: string, bodies: Record<string, unknown>) {
  for (const [path, body] of Object.entries(bodies)) {
    await page.route(new RegExp(`${base && `/${base}`}/${path}(\\?|$)`), (r) =>
      r.fulfill({ json: typeof body === 'function' ? body(new URL(r.request().url()).searchParams) : body })
    );
  }
}

async function notFound(page: Page) {
  await page.route(/\/(auth|stats|shares|shared|comparisons|merges|imports)(\/|\?|$)/, (r) =>
    r.fulfill({ status: 404, json: { detail: 'Not Found' } })
  );
}

const dailyHistory = (days: number) =>
  Array.from({ length: days }, (_, i) => ({
    period: `${dayAgo(days - 1 - i)}T00:00:00`, count: listensOn(dayAgo(days - 1 - i))
  }));

export async function withHistory(page: Page, days = HISTORY_DAYS) {
  await answer(page, 'stats', { history: dailyHistory(days) });
}

export async function signedIn(page: Page, { theme = 'mocha', username = 'paul', admin = false } = {}) {
  await page.addInitScript((t) => localStorage.setItem('tw-theme', t), theme);
  await notFound(page);
  await answer(page, 'auth', {
    me: { username, is_admin: admin, timezone: TZ, tidal_user_id: '1', weekly_report_webhook: null }
  });
  await answer(page, 'stats', overview);
  await withHistory(page);
}

export async function shared(page: Page, token: string, over: Record<string, unknown> = {}) {
  await notFound(page);
  await answer(page, `shared/${token}`, {
    ...overview,
    ...over,
    scope: { floor: null, ceiling: null, tz: TZ },
    years: [{ year: 2025, listens: 9000 }],
    history: dailyHistory(HISTORY_DAYS)
  });
}

/** The contrast of a text on a colour token, or else on the nearest background, which has to be opaque. */
export const contrast = (text: Locator, token?: `--${string}`) => text.evaluate((el, token) => {
  const paint = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!;
  const luminance = (color: string) => {
    paint.clearRect(0, 0, 1, 1);
    paint.fillStyle = color;
    paint.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = paint.getImageData(0, 0, 1, 1).data;
    if (a < 255) return null;
    const [x, y, z] = [r, g, b].map((v) => (v <= 10 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4));
    return 0.2126 * x + 0.7152 * y + 0.0722 * z;
  };
  let behind: Element | null = el;
  while (behind && /, 0\)$/.test(getComputedStyle(behind).backgroundColor)) behind = behind.parentElement;
  const { color } = getComputedStyle(el);
  const background = token
    ? getComputedStyle(el).getPropertyValue(token) : getComputedStyle(behind!).backgroundColor;
  const pair = [color, background].map(luminance);
  if (pair.includes(null)) throw new Error('not opaque');
  const [dark, light] = (pair as number[]).sort((a, b) => a - b);
  return (light + 0.05) / (dark + 0.05);
}, token);

export const artist = (name: string): Record<string, unknown> => ({
  artist: {
    artist: name, listens: 409, seconds: 94_888, unknown_duration_listens: 0, rank: 1, image_url: null,
    first_listen: '2024-03-03T12:00:00Z', last_listen: ago(0),
    tags: ['electronic', 'french house', 'disco'], hours: clock, weekdays: overview.weekday
  },
  'top-tracks': limited(TOP.map(([, , track], i) => ({
    track, artist: name, count: 60 - i * 4, image_url: null
  }))),
  'top-albums': limited(['Discovery', 'Random Access Memories', 'Homework'].map((album, i) => ({
    album, artist: name, count: [297, 88, 27][i], image_url: null
  }))),
  recent: limited(Array.from({ length: 12 }, (_, i) => ({
    id: i + 1, track: TOP[i][2], artist: name, album: 'Discovery', played_at: ago(i / 3), image_url: null
  })))
});

const heard = { first_listen: '2024-03-03T12:00:00Z', last_listen: ago(0) };

export const album = (name: string, by = 'Daft Punk'): Record<string, unknown> => ({
  album: {
    artist: by, album: name, listens: 297, seconds: 70_200, unknown_duration_listens: 0, image_url: null,
    ...heard, year: 2001, track_count: 14, hours: clock, weekdays: overview.weekday
  },
  'top-tracks': limited(TOP.map(([, , title], i) => ({
    track: title, artist: by, count: 60 - i * 4, image_url: null
  }))),
  'album-runs': { total: 8, runs: [2, 9, 30, 55, 300].map((days) => run(name, by, days, 14, 3660)) }
});

export const track = (name: string, by = 'Daft Punk'): Record<string, unknown> => ({
  track: {
    artist: by, track: name, album: 'Discovery', listens: 60, seconds: 12_420, unknown_duration_listens: 0,
    image_url: null, ...heard, duration_sec: 207, loved: true, hours: clock, weekdays: overview.weekday,
    albums: [['Discovery', 48], ['Alive 2007', 9], [LONG, 3]].map(([title, listens]) => (
      { album: title, listens, image_url: null }
    ))
  },
  recent: limited(Array.from({ length: 20 }, (_, i) => ({
    id: i + 1, track: name, artist: by, album: 'Discovery', played_at: ago(i * 1.7), image_url: null
  })))
});

/** With as many artists as the page asks for. */
export const genre = (name: string): Record<string, unknown> => ({
  genre: { genre: name, listens: 1284, seconds: 291_600, unknown_duration_listens: 0, artists: 100 },
  'top-artists': limited(Array.from({ length: 100 }, (_, i) => ({
    artist: TOP[i]?.[0] ?? `Artist ${i + 1}`, count: 200 - i, image_url: null
  })))
});

/** Answers the page of one artist, album, track or genre. */
export async function withDetail(page: Page, bodies: Record<string, unknown>) {
  await answer(page, 'stats', bodies);
}

export async function withArtist(page: Page, name: string, over: Record<string, unknown> = {}) {
  await withDetail(page, { ...artist(name), ...over });
}

export async function withInsights(page: Page, over: Record<string, unknown> = {}) {
  await answer(page, 'stats', { ...insights, ...over });
}

const PARTNER = 'abcdefghijklmno';
const since = '2026-10-01T00:00:00Z';

export const comparison = {
  id: 1, partner: PARTNER, created_at: since, overlap: 0.63,
  listens: { you: 1688, partner: 602 }, shared_artists: 4,
  shared: [
    { artist: 'Daft Punk', you: 200, partner: 97 },
    { artist: 'Angus & Julia Stone', you: 253, partner: 69 },
    { artist: 'Godspeed You! Black Emperor', you: 50, partner: 94 },
    { artist: 'Kavinsky', you: 1114, partner: 1106 }
  ],
  only_you: [{ artist: 'Billy Joel', count: 12 }],
  only_partner: [{ artist: 'Sigur Rós', count: 7 }]
};

const yearEnd = (track: string, artist: string, played_at: string) => (
  { track, artist, album: 'Discovery', played_at, image_url: null }
);

export const yearReview = {
  year: 2025,
  summary: { ...totals, total_listens: 12_480, total_seconds: 2_880_000 },
  previous: { ...totals, total_listens: 10_400 },
  top_artists: TOP.slice(0, 6).map(([artist], i) => ({ artist, ...plays(640 - i * 70), image_url: null })),
  top_tracks: TOP.slice(0, 6).map(([artist, , track], i) => ({ track, artist, ...plays(88 - i * 7) })),
  top_albums: TOP.slice(0, 6).map(([artist, album], i) => ({ album, artist, ...plays(300 - i * 30), image_url: null })),
  months: Array.from({ length: 12 }, (_, i) => ({
    month: i + 1, listens: 800 + ((i * 317) % 900), seconds: 180_000 + i * 4000, artists: 40, top_artist: TOP[i][0]
  })),
  busiest_day: { date: '2025-06-07', listens: 142, top_artist: 'Boards of Canada' },
  first_listen: yearEnd('Nightcall', 'Kavinsky', '2025-01-01T00:15:00+01:00'),
  last_listen: yearEnd('Roads', 'Portishead', '2025-12-31T23:50:00+01:00'),
  new_artists: {
    count: 87,
    top: [{ artist: 'Sigur Rós', first_listen: '2025-03-10T18:10:00+01:00', listens: 64, image_url: null }]
  },
  genres: { genres: [{ genre: 'electronic', listens: 5000, artists: 40 }], artists: 143, tagged_artists: 143 },
  decades: { decades: [{ decade: 2010, listens: 6000 }], known: 6000, unknown: 0, pending: 0 },
  longest_streak: { days: 41, start: '2025-02-01', end: '2025-03-13' },
  album_runs: { total: 0, runs: [] }
};
const years = [{ year: 2026, listens: 900 }, { year: 2025, listens: 12_480 }];

/** Three sessions, the newest listen first. Honours the filters the page can be opened with. */
export const listens = (query: URLSearchParams) => TOP.map(([artist, album, track], i) => ({
  id: 100 - i, track, artist, album, played_at: ago(Math.floor(i / 4) + i / 400), duration_sec: 230,
  source: i % 3 ? 'scrobble' : 'spotify', image_url: null
})).filter((row) =>
  (['artist', 'album', 'track'] as const).every((key) => !query.has(key) || query.get(key) === row[key]));

const importJob = {
  id: 7, filename: `${LONG}.json`, source: 'spotify', status: 'done', error: null,
  read: 15_230, skipped: 312, too_short: 2104, duplicates: 4100, added: 8714,
  first_played_at: '2019-03-02T09:14:00Z', last_played_at: '2021-06-30T22:01:00Z', created_at: since, finished_at: since
};
const admins = [
  { id: 1, username: 'paul', is_admin: true, tidal_linked: true, created_at: since, listens: 12_345 },
  { id: 2, username: PARTNER, is_admin: false, tidal_linked: false, created_at: since, listens: 0 }
];
const spellings = {
  suggestions: [{ names: [{ artist: 'The National', listens: 120 }, { artist: LONG, listens: 3 }], listens: 123 }],
  merges: [{ canonical: 'Sigur Rós', listens: 40, variants: [{ artist: 'Sigur Ros', listens: 12 }] }]
};

type Shown = { bodies: Record<string, unknown>; shows: string };
/** `shows` only stands there once the data has arrived. */
export type TitlePage = Shown & { name: string; path: string; eyebrow: string; title: string; empty?: Shown };

export const titlePages: TitlePage[] = [
  {
    name: 'year index', path: '/year', eyebrow: 'year', title: 'Year',
    bodies: { 'stats/years': [] }, shows: 'No listens yet.'
  },
  {
    name: 'year review', path: '/year/2025', eyebrow: 'year in review', title: '2025',
    bodies: { 'stats/years': years, 'stats/year/2025': yearReview }, shows: 'That was 2025.',
    empty: {
      bodies: {
        'stats/years': years,
        'stats/year/2025': {
          ...yearReview, summary: { ...totals, total_listens: 0, total_seconds: 0 }, top_artists: []
        }
      },
      shows: 'No listens in 2025.'
    }
  },
  {
    name: 'compare', path: '/compare', eyebrow: 'compare', title: 'Compare',
    bodies: {
      comparisons: {
        pairs: [{ id: 1, partner: PARTNER, created_at: since }], invites: [{ token: LONG, created_at: since }]
      }
    },
    shows: PARTNER,
    empty: { bodies: { comparisons: { pairs: [], invites: [] } }, shows: 'Nobody yet. Send someone an invite link.' }
  },
  {
    name: 'comparison', path: '/compare/1', eyebrow: 'compare · last 30 days', title: `You and ${PARTNER}`,
    bodies: { 'comparisons/1': comparison }, shows: 'Shared artists',
    empty: {
      bodies: {
        'comparisons/1': {
          ...comparison, overlap: null, listens: { you: 0, partner: 0 }, shared_artists: 0,
          shared: [], only_you: [], only_partner: []
        }
      },
      shows: 'You have no listens in this range.'
    }
  },
  {
    name: 'invite', path: '/compare/invite/TOK', eyebrow: 'compare',
    title: `${PARTNER} wants to compare listening with you`,
    bodies: { 'comparisons/invites/TOK': { inviter: PARTNER, own: false } }, shows: 'Not now'
  },
  {
    name: 'history', path: '/history', eyebrow: 'history', title: 'Listening history',
    bodies: { 'stats/recent': listens }, shows: 'Aerodynamic',
    empty: { bodies: { 'stats/recent': [] }, shows: 'No listens match these filters.' }
  },
  {
    name: 'import', path: '/import', eyebrow: 'your data', title: 'Import older history',
    bodies: { imports: [importJob] }, shows: '8,714 added',
    empty: { bodies: { imports: [] }, shows: 'No imports yet.' }
  },
  {
    name: 'scrobbling', path: '/scrobbling', eyebrow: 'your data', title: 'Scrobbling',
    bodies: { 'auth/scrobble-tokens': [{ id: 1, label: LONG.slice(0, 40), created_at: since, last_used_at: since }] },
    shows: 'Revoke',
    empty: { bodies: { 'auth/scrobble-tokens': [] }, shows: 'No tokens yet.' }
  },
  {
    name: 'spellings', path: '/spellings', eyebrow: 'your data', title: 'Spellings',
    bodies: { merges: spellings }, shows: 'The National',
    empty: { bodies: { merges: { suggestions: [], merges: [] } }, shows: 'Nothing merged yet.' }
  },
  {
    name: 'admin', path: '/admin', eyebrow: 'admin', title: 'Admin',
    bodies: {
      'auth/admin/users': admins,
      'auth/admin/allowlist': {
        mode: 'allowlist', entries: [{ email: 'carol@example.org', fixed: false, ignored: false, added_at: since }]
      }
    },
    shows: 'carol@example.org',
    empty: {
      bodies: { 'auth/admin/users': admins, 'auth/admin/allowlist': { mode: 'allowlist', entries: [] } },
      shows: 'Nobody is on the allowlist yet.'
    }
  }
];

export async function withTitlePage(page: Page, { bodies }: Shown) {
  await answer(page, '', bodies);
}
