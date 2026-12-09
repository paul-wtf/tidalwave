import { describe, it, expect } from 'vitest';
import {
  weekdayName, formatRelative, formatLocalDate, formatLongDate, formatLongDateTime, formatPeriod, formatDateTime,
  durationStat, formatDuration
} from './format';

describe('weekdayName', () => {
  it('maps index 0 to Monday and 6 to Sunday', () => {
    expect(weekdayName(0)).toBe('Mon');
    expect(weekdayName(6)).toBe('Sun');
  });
});

describe('formatRelative', () => {
  const now = new Date('2026-11-06T12:00:00Z');
  const ago = (ms: number) => new Date(now.getTime() - ms).toISOString();
  it.each([
    [5_000, 'just now'],
    [59_000, 'just now'],
    [60_000, '1 min ago'],
    [3 * 60_000, '3 min ago'],
    [59 * 60_000, '59 min ago'],
    [3_600_000, '1 h ago'],
    [2 * 3_600_000, '2 h ago'],
    [23 * 3_600_000, '23 h ago'],
    [24 * 3_600_000, '1 day ago'],
    [4 * 24 * 3_600_000, '4 days ago']
  ])('%d ms -> %s', (ms, expected) => {
    expect(formatRelative(ago(ms), now)).toBe(expected);
  });
  it('treats future timestamps as just now', () => {
    expect(formatRelative(new Date(now.getTime() + 5000).toISOString(), now)).toBe('just now');
  });
});

describe('formatLocalDate', () => {
  it('formats in UTC', () => {
    expect(formatLocalDate('2026-11-05T23:30:00Z', 'UTC')).toBe('2026-11-05');
  });
  it('rolls over midnight in a zone ahead of UTC', () => {
    expect(formatLocalDate('2026-11-05T23:30:00Z', 'Europe/Berlin')).toBe('2026-11-06');
  });
  it('rolls back in a zone behind UTC', () => {
    expect(formatLocalDate('2026-11-06T02:00:00Z', 'America/New_York')).toBe('2026-11-05');
  });
});

describe('owner wall time', () => {
  const berlin = '2024-11-08T00:30:00+01:00';
  it('takes the date from the string when no timezone is given', () => {
    expect(formatLocalDate(berlin, null)).toBe('2024-11-08');
    expect(formatLongDate(berlin, null)).toBe('8 Nov 2024');
  });
  it('formats a human date in the given timezone', () => {
    expect(formatLongDate('2024-11-07T23:30:00Z', 'UTC')).toBe('7 Nov 2024');
    expect(formatLongDate('2024-11-07T23:30:00Z', 'Europe/Berlin')).toBe('8 Nov 2024');
  });
  it('formats date and time in the given timezone, or from the wall time', () => {
    expect(formatDateTime('2024-11-07T23:30:00Z', 'Europe/Berlin')).toMatch(/8 Nov.*00:30|Nov 8.*(12:30 AM|00:30)/);
    expect(formatDateTime('2024-11-07T23:30:00Z', 'UTC')).toMatch(/7 Nov.*23:30|Nov 7.*(11:30 PM|23:30)/);
    expect(formatDateTime(berlin, null)).toMatch(/8 Nov.*00:30|Nov 8.*(12:30 AM|00:30)/);
  });
});

describe('durationStat', () => {
  it('hands the seconds over as a number with the duration format', () => {
    expect(durationStat(3, 7200)).toEqual({ value: 7200, format: formatDuration });
    expect(durationStat(0, 0)).toEqual({ value: 0, format: formatDuration });
  });

  it('shows a dash while durations are still being resolved', () => {
    expect(durationStat(3, 0)).toEqual({ value: '–', sub: 'resolving durations…' });
    expect(durationStat(3, 0, 3)).toEqual({ value: '–', sub: 'resolving durations…' });
  });

  it('says how many listens have no known length', () => {
    expect(durationStat(3, 7200, 1)).toEqual({
      value: 7200, format: formatDuration, sub: '1 without a known length'
    });
    expect(durationStat(5000, 7200, 2104).sub).toBe(`${(2104).toLocaleString()} without a known length`);
    expect(durationStat(3, 7200, 0)).toEqual({ value: 7200, format: formatDuration });
  });
});

describe('formatLongDateTime', () => {
  it('adds the time of day in the given timezone', () => {
    expect(formatLongDateTime('2026-11-10T19:15:00Z', 'Europe/Berlin')).toBe('10 Nov 2026, 20:15');
  });

  it('keeps the wall clock of the timestamp without a timezone', () => {
    expect(formatLongDateTime('2026-11-10T20:15:00+01:00', null)).toBe('10 Nov 2026, 20:15');
  });
});

describe('formatPeriod', () => {
  it('names the day of a daily or weekly bucket and the month of a monthly one', () => {
    expect(formatPeriod('2026-11-04T00:00:00', 'day')).toBe('4 Nov 2026');
    expect(formatPeriod('2026-11-02T00:00:00', 'week')).toBe('2 Nov 2026');
    expect(formatPeriod('2026-11-01T00:00:00', 'month')).toBe('Nov 2026');
  });
});
