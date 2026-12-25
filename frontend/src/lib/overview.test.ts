import { describe, expect, it } from 'vitest';
import {
  busiestLabel, changePart, durationNote, eyebrow, headline, headSide, hourText, metricText,
  overviewSentence, quietStretch, sentenceText
} from './overview';

const week = [3, 2, 4, 1, 6, 30, 8]; // Monday first
const clock = [4, 2, 1, 0, 0, 0, 1, 3, 8, 14, 19, 22, 18, 16, 15, 17, 24, 31, 45, 58, 66, 52, 38, 21];
const noWeek = new Array<number>(7).fill(0);
const noClock = new Array<number>(24).fill(0);

describe('overviewSentence', () => {
  it('says when and whom', () => {
    const parts = overviewSentence(week, clock, 'Daft Punk', 100);
    expect(sentenceText(parts)).toBe('Mostly Saturdays, around 8 pm. Mostly Daft Punk.');
    expect(parts.filter((p) => p.strong).map((p) => p.text)).toEqual(['Saturdays', '8 pm', 'Daft Punk']);
  });

  it('leaves out a clause without data', () => {
    expect(sentenceText(overviewSentence(week, clock, null, 100))).toBe('Mostly Saturdays, around 8 pm.');
    expect(sentenceText(overviewSentence(noWeek, noClock, 'Daft Punk', 100))).toBe('Mostly Daft Punk.');
    expect(sentenceText(overviewSentence(week, noClock, null, 100))).toBe('Mostly Saturdays.');
    expect(sentenceText(overviewSentence(noWeek, clock, null, 100))).toBe('Mostly around 8 pm.');
  });

  it('says so when nothing was played', () => {
    expect(sentenceText(overviewSentence(week, clock, 'Daft Punk', 0))).toBe('Nothing played in this range.');
  });
});

it('writes hours on a 12-hour clock', () => {
  expect([0, 1, 11, 12, 13, 20, 23].map(hourText))
    .toEqual(['12 am', '1 am', '11 am', '12 pm', '1 pm', '8 pm', '11 pm']);
});

it('writes a value in the unit of its metric', () => {
  expect(metricText('listens', 103)).toBe('103 songs');
  expect(metricText('listens', 1)).toBe('1 song');
  expect(metricText('artists', 14)).toBe('14 artists');
  expect(metricText('artists', 1)).toBe('1 artist');
  expect(metricText('seconds', 4320)).toBe('1h 12m');
});

it('splits a total into the number and its unit', () => {
  expect(headline('listens', 1237)).toEqual({ statement: '1,237', unit: 'songs' });
  expect(headline('listens', 1)).toEqual({ statement: '1', unit: 'song' });
  expect(headline('artists', 95)).toEqual({ statement: '95', unit: 'artists' });
  expect(headline('seconds', 7200)).toEqual({ statement: '2h 0m', unit: 'listened' });
});

it('writes the change against the previous period, in one piece', () => {
  expect(changePart(110, 100)).toEqual({ text: '+10\u00a0%\u00a0vs.\u00a0previous', tone: 'up' });
  expect(changePart(90, 100)).toEqual({ text: '\u221210\u00a0%\u00a0vs.\u00a0previous', tone: 'down' });
  expect(changePart(1001, 1000)).toEqual({ text: '±0\u00a0%\u00a0vs.\u00a0previous' });
  expect(changePart(999, 1000)).toEqual({ text: '±0\u00a0%\u00a0vs.\u00a0previous' });
  expect(changePart(5, 0)).toBeNull();
  expect(changePart(5, undefined)).toBeNull();
});

it('writes a note about listens without a known length', () => {
  expect(durationNote(50, 7200, 34)).toBe('34 listens without a known length');
  expect(durationNote(50, 7200, 1)).toBe('1 listen without a known length');
  expect(durationNote(5000, 7200, 2104)).toBe('2,104 listens without a known length');
  expect(durationNote(3, 0, 3)).toBe('resolving the durations of these listens…');
  expect(durationNote(50, 7200, 0)).toBeNull();
  expect(durationNote(50, 7200, undefined)).toBeNull();
  expect(durationNote(0, 0, 0)).toBeNull();
});

describe('busiestLabel', () => {
  it('names the busiest bucket', () => {
    expect(busiestLabel('2026-12-12T00:00:00', 'day', 103, 'listens'))
      .toEqual({ label: 'Sat, Dec 12', text: 'busiest day · 103 songs' });
    expect(busiestLabel('2026-12-07T00:00:00', 'week', 410, 'listens'))
      .toEqual({ label: 'Dec 7 – Dec 13', text: 'busiest week · 410 songs' });
    expect(busiestLabel('2026-11-01T00:00:00', 'month', 14, 'artists'))
      .toEqual({ label: 'Nov 1 – Nov 30', text: 'busiest month · 14 artists' });
    expect(busiestLabel('20', 'hour', 66, 'listens'))
      .toEqual({ label: '8 pm', text: 'busiest hour · 66 songs' });
  });

  const labelAt = (period: string, bucket: 'day' | 'week' | 'month') =>
    busiestLabel(`${period}T00:00:00`, bucket, 5, 'listens', '2026-12-25').label;

  it('leaves the year out for a bucket in the current year', () => {
    expect(labelAt('2026-12-12', 'day')).toBe('Sat, Dec 12');
    expect(labelAt('2026-12-07', 'week')).toBe('Dec 7 – Dec 13');
    expect(labelAt('2026-11-01', 'month')).toBe('Nov 1 – Nov 30');
  });

  it('adds the year to a bucket that is not entirely in the current year', () => {
    expect(labelAt('2025-12-13', 'day')).toBe('Sat, Dec 13, 2025');
    expect(labelAt('2025-11-01', 'month')).toBe('Nov 1, 2025 – Nov 30, 2025');
    expect(labelAt('2025-12-29', 'week')).toBe('Dec 29, 2025 – Jan 4, 2026');
  });
});

it('puts the headline where the ridge is low', () => {
  expect(headSide([9, 1, 1, 1])).toBe('right');
  expect(headSide([1, 1, 1, 9])).toBe('left');
  expect(headSide([0, 0, 0, 0])).toBe('left');
  expect(headSide([1, 9, 1])).toBe('left');
});

it('finds the quietest three hours', () => {
  expect(quietStretch(clock)).toBe(3);
  expect(quietStretch([0, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 0, 0])).toBe(22);
});

it('writes the eyebrow in lower case', () => {
  expect(eyebrow('overview', { from: '2026-11-26', to: '2026-12-25' }, '2026-12-25'))
    .toBe('overview · nov 26 – dec 25');
  expect(eyebrow('overview', null, '2026-12-25')).toBe('overview');
});
