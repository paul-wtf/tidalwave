import { describe, it, expect } from 'vitest';
import { addDays, clampSpan, diffDays, lastDays, localDate, overlap, spanDays } from './days';

const HISTORY = { from: '2021-05-27', to: '2026-12-25' };

describe('days', () => {
  it('adds days across a month end', () => {
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
  });

  it('counts the difference and the inclusive length', () => {
    expect(diffDays('2026-11-26', '2026-12-25')).toBe(29);
    expect(spanDays({ from: '2026-11-26', to: '2026-12-25' })).toBe(30);
  });

  it('spans a number of days ending on a day', () => {
    expect(lastDays(30, '2026-12-25')).toEqual({ from: '2026-11-26', to: '2026-12-25' });
    expect(lastDays(1, '2026-03-01')).toEqual({ from: '2026-03-01', to: '2026-03-01' });
  });

  it('reads the date in the given timezone', () => {
    expect(localDate(new Date('2026-11-06T23:30:00Z'), 'Europe/Berlin')).toBe('2026-11-07');
  });

  it('cuts a span to the bounds', () => {
    expect(clampSpan({ from: '2021-05-01', to: '2021-06-30' }, HISTORY))
      .toEqual({ from: '2021-05-27', to: '2021-06-30' });
    expect(clampSpan({ from: '2026-12-01', to: '2027-01-31' }, HISTORY))
      .toEqual({ from: '2026-12-01', to: '2026-12-25' });
  });

  it('collapses a span outside the bounds onto the nearer end', () => {
    expect(clampSpan({ from: '2020-01-01', to: '2020-01-31' }, HISTORY))
      .toEqual({ from: '2021-05-27', to: '2021-05-27' });
    expect(clampSpan({ from: '2027-01-01', to: '2027-01-31' }, HISTORY))
      .toEqual({ from: '2026-12-25', to: '2026-12-25' });
  });

  it('finds the days two spans share, down to a single one', () => {
    expect(overlap({ from: '2021-05-01', to: '2021-05-27' }, HISTORY))
      .toEqual({ from: '2021-05-27', to: '2021-05-27' });
    expect(overlap({ from: '2026-12-25', to: '2027-01-31' }, HISTORY))
      .toEqual({ from: '2026-12-25', to: '2026-12-25' });
    expect(overlap({ from: '2021-05-01', to: '2021-05-26' }, HISTORY)).toBeNull();
    expect(overlap({ from: '2026-12-26', to: '2027-01-31' }, HISTORY)).toBeNull();
  });
});
