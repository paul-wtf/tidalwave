import { describe, expect, it } from 'vitest';
import type { Records } from '#lib/api/client.ts';
import {
  heatmapBounds, heatmapSelection, insightsMeta, latestOnThisDay, recordsSentence, streakStatement
} from '#lib/insightsHead.ts';
import { historyHref } from '#lib/links.ts';
import { sentenceText as rawText, type SentencePart } from '#lib/overview.ts';

const today = '2026-12-25';
const records: Records = {
  longest_streak: { days: 41, start: '2026-03-02', end: '2026-04-11' },
  current_streak: { days: 12, start: '2026-12-14' },
  busiest_day: { date: '2026-08-14', listens: 143 },
  longest_session: { start: '2026-08-14T18:02:00+02:00', listens: 61, seconds: 13400 }
};
const none: Records = {
  longest_streak: null, current_streak: null, busiest_day: null, longest_session: null
};
const next = { total: 1237, reached: [], next: { count: 2500, remaining: 1263 } };
const plain = (text: string) => text.replaceAll('\u00a0', ' ');
const sentenceText = (parts: SentencePart[]) => plain(rawText(parts));
const strong = (parts: SentencePart[]) => parts.filter((p) => p.strong).map((p) => plain(p.text));

describe('dates in the head', () => {
  const never = { ...records, current_streak: null };

  it('stay on one line, and a span breaks only after its dash', () => {
    expect(rawText(recordsSentence(records, '', today))).toBe(
      'Longest streak 41 days, Mar\u00a02\u00a0– Apr\u00a011. Busiest day Aug\u00a014 with 143 listens.'
    );
    expect(insightsMeta(records, null, '', null, today).map(rawText)).toEqual([
      'longest session Aug\u00a014, 3h 43m, 61 listens', 'streak since Dec\u00a014'
    ]);
    expect(rawText(insightsMeta(never, null, '', null, today)[1])).toBe('streak Mar\u00a02\u00a0– Apr\u00a011');
  });

  it('keep the year with the day', () => {
    expect(rawText(insightsMeta(never, null, '', null, '2027-01-02')[1]))
      .toBe('streak Mar\u00a02,\u00a02026\u00a0– Apr\u00a011,\u00a02026');
  });
});

describe('streakStatement', () => {
  it('states the current streak, else the longest', () => {
    expect(streakStatement(records)).toEqual({ statement: '12', unit: 'days in a row' });
    expect(streakStatement({ ...records, current_streak: { days: 1, start: today } }))
      .toEqual({ statement: '1', unit: 'day in a row' });
    expect(streakStatement({ ...records, current_streak: null }))
      .toEqual({ statement: '41', unit: 'days, longest streak' });
    expect(streakStatement({
      ...records, current_streak: null, longest_streak: { days: 1, start: today, end: today }
    })).toEqual({ statement: '1', unit: 'day, longest streak' });
    expect(streakStatement(none)).toBeNull();
  });
});

describe('recordsSentence', () => {
  it('tells the longest streak and the busiest day, with a link to that day', () => {
    const parts = recordsSentence(records, '', today);
    expect(sentenceText(parts)).toBe(
      'Longest streak 41 days, Mar 2 – Apr 11. Busiest day Aug 14 with 143 listens.'
    );
    expect(strong(parts)).toEqual(['41 days', '143 listens']);
    expect(parts.find((p) => p.href))
      .toEqual({ text: 'Aug\u00a014', href: historyHref('', { date: '2026-08-14' }) });
  });

  it('gives the year of dates outside this one', () => {
    expect(sentenceText(recordsSentence(records, '', '2027-01-02'))).toBe(
      'Longest streak 41 days, Mar 2, 2026 – Apr 11, 2026. Busiest day Aug 14, 2026 with 143 listens.'
    );
  });

  it('uses the singular for one day and one listen', () => {
    const one = {
      ...records,
      longest_streak: { days: 1, start: '2026-03-02', end: '2026-03-02' },
      current_streak: { days: 1, start: today },
      busiest_day: { date: '2026-03-02', listens: 1 }
    };
    expect(sentenceText(recordsSentence(one, '', today)))
      .toBe('Longest streak 1 day, Mar 2. Busiest day Mar 2 with 1 listen.');
  });

  it('names the range when the current streak is longer than the longest inside it', () => {
    const week = {
      ...records,
      longest_streak: { days: 7, start: '2026-12-19', end: today },
      current_streak: { days: 26, start: '2026-11-30' }
    };
    const parts = recordsSentence(week, '', today);
    expect(sentenceText(parts)).toBe(
      'Longest streak in this range 7 days, Dec 19 – Dec 25. Busiest day Aug 14 with 143 listens.'
    );
    expect(strong(parts)).toEqual(['7 days', '143 listens']);
  });

  it('does not repeat the longest streak when it is the statement', () => {
    expect(sentenceText(recordsSentence({ ...records, current_streak: null }, '', today)))
      .toMatch(/^Busiest day /);
  });

  it('keeps the link under the base of a shared view', () => {
    expect(recordsSentence(records, '/s/tok', today).find((p) => p.href)?.href)
      .toBe('/s/tok/history?date=2026-08-14');
  });

  it('says so when nothing was played', () => {
    expect(sentenceText(recordsSentence(none, '', today))).toBe('Nothing played in this range.');
  });
});

describe('insightsMeta', () => {
  const session = (tz: string | null, over: Partial<NonNullable<Records['longest_session']>> = {}) =>
    insightsMeta(
      { ...records, longest_session: { ...records.longest_session!, ...over } },
      null, '', tz, today
    )[0];

  it('lists the next milestone and the longest session', () => {
    const meta = insightsMeta(records, next, '', 'Europe/Berlin', today);
    expect(meta.map(sentenceText)).toEqual([
      '1,263 listens to 2,500', 'longest session Aug 14, 3h 43m, 61 listens', 'streak since Dec 14'
    ]);
    expect(strong(meta[0])).toEqual(['1,263']);
    expect(strong(meta[1])).toEqual(['3h 43m']);
  });

  const streakItem = (over: Partial<Records> = {}, on = today) =>
    insightsMeta({ ...records, longest_session: null, ...over }, null, '', null, on).at(-1);

  it('ends with the start of the current streak', () => {
    const item = streakItem()!;
    expect(sentenceText(item)).toBe('streak since Dec 14');
    expect(strong(item)).toEqual(['Dec 14']);
  });

  it('ends with the days of the longest streak when that is the statement', () => {
    const item = streakItem({ current_streak: null })!;
    expect(sentenceText(item)).toBe('streak Mar 2 – Apr 11');
    expect(strong(item)).toEqual(['Mar 2 – Apr 11']);
  });

  it('gives the year of streak dates outside this one', () => {
    expect(sentenceText(streakItem({}, '2027-01-02')!)).toBe('streak since Dec 14, 2026');
    expect(sentenceText(streakItem({ current_streak: null }, '2027-01-02')!))
      .toBe('streak Mar 2, 2026 – Apr 11, 2026');
  });

  it('does not date a current streak that the sentence already dates as the longest', () => {
    const running = { days: 41, start: '2026-03-02' };
    expect(streakItem({ current_streak: running })).toBeUndefined();
  });

  it('dates no streak when there is none', () => {
    expect(streakItem({ current_streak: null, longest_streak: null })).toBeUndefined();
  });

  it('links the longest session to its day and start in History', () => {
    expect(session('Europe/Berlin').find((p) => p.href)).toEqual({
      text: 'Aug\u00a014',
      href: historyHref('', { date: '2026-08-14', session: '2026-08-14T18:02:00+02:00' })
    });
  });

  it('dates the session in the viewer timezone, or as sent without one', () => {
    const late = { start: '2026-08-14T23:30:00+00:00' };
    expect(sentenceText(session('Europe/Berlin', late))).toContain('Aug 15');
    expect(sentenceText(session(null, late))).toContain('Aug 14');
  });

  it('leaves out an unknown duration', () => {
    const parts = session('Europe/Berlin', { seconds: 0 });
    expect(sentenceText(parts)).toBe('longest session Aug 14, 61 listens');
    expect(strong(parts)).toEqual([]);
  });

  it('uses the singular for one listen', () => {
    expect(sentenceText(session('Europe/Berlin', { listens: 1 }))).toMatch(/, 1 listen$/);
    const last = { total: 2499, reached: [], next: { count: 2500, remaining: 1 } };
    expect(sentenceText(insightsMeta(none, last, '', null, today)[0])).toBe('1 listen to 2,500');
  });

  it('leaves out what it does not know', () => {
    expect(insightsMeta(records, null, '', null, today).map(sentenceText)).toEqual([
      'longest session Aug 14, 3h 43m, 61 listens', 'streak since Dec 14'
    ]);
    expect(insightsMeta(none, { ...next, next: null }, '', null, today)).toEqual([]);
    expect(insightsMeta(none, null, '', null, today)).toEqual([]);
  });
});

describe('latestOnThisDay', () => {
  it('picks the most recent year with listens on this day', () => {
    const years = [
      { year: 2021, listens: 3, top_tracks: [] },
      { year: 2025, listens: 0, top_tracks: [] },
      {
        year: 2023, listens: 12,
        top_tracks: [{ track: 'Storm', artist: 'Godspeed You! Black Emperor', count: 3 }]
      }
    ];
    expect(latestOnThisDay(years)?.year).toBe(2023);
    expect(latestOnThisDay([])).toBeNull();
  });
});

describe('heatmap window', () => {
  it('asks for the year that ends with the selection', () => {
    expect(heatmapBounds({ from: '2026-11-26', to: '2026-12-25' }))
      .toEqual({ start: '2025-12-26', end: '2026-12-26' });
    expect(heatmapBounds({ from: '2021-05-27', to: '2026-12-25' }))
      .toEqual({ start: '2025-12-26', end: '2026-12-26' });
  });

  it('highlights the selection unless it fills the year', () => {
    expect(heatmapSelection({ from: '2026-11-26', to: '2026-12-25' }))
      .toEqual({ from: '2026-11-26', to: '2026-12-25' });
    expect(heatmapSelection({ from: '2025-12-27', to: '2026-12-25' }))
      .toEqual({ from: '2025-12-27', to: '2026-12-25' });
    expect(heatmapSelection({ from: '2025-12-26', to: '2026-12-25' })).toBeNull();
    expect(heatmapSelection({ from: '2021-05-27', to: '2026-12-25' })).toBeNull();
  });
});
