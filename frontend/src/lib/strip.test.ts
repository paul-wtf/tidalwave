import { describe, it, expect } from 'vitest';
import { addDays } from './days';
import {
  smooth, viewLength, centreView, keepInside, moveSpan, centreOn, resizeSpan, xOf, dayAt,
  stripLabels, yearMarks, spanText, ariaText, dayCount
} from './strip';

const HISTORY = { from: '2021-05-27', to: '2026-12-25' };   // 2039 days
const WEEK = { from: '2026-12-19', to: '2026-12-25' };
const viewOf = (from: string, days: number) => ({ from, to: addDays(from, days - 1) });
const texts = (from: string, days: number) => stripLabels(viewOf(from, days)).map((l) => l.text);

describe('view', () => {
  it('view length is twelve selections between 84 days and the history', () => {
    expect(viewLength(7, 2039)).toBe(84);
    expect(viewLength(30, 2039)).toBe(360);
    expect(viewLength(90, 2039)).toBe(1080);
    expect(viewLength(365, 2039)).toBe(2039);
    expect(viewLength(7, 3)).toBe(3);
  });
  it('centres the view on the selection and clamps it to the history', () => {
    expect(centreView(WEEK, 84, HISTORY)).toEqual({ from: '2026-10-03', to: '2026-12-25' });
  });
  it('moves the view only as far as the selection needs', () => {
    const view = { from: '2026-10-03', to: '2026-12-25' };
    expect(keepInside(view, { from: '2026-09-20', to: '2026-09-26' }, HISTORY)).toEqual({ from: '2026-09-20', to: '2026-12-12' });
    expect(keepInside(view, WEEK, HISTORY)).toEqual(view);
  });
  it('moves the view forward to a later selection', () => {
    expect(keepInside({ from: '2026-01-01', to: '2026-03-25' }, { from: '2026-04-01', to: '2026-04-07' }, HISTORY))
      .toEqual({ from: '2026-01-14', to: '2026-04-07' });
  });
});

describe('selection', () => {
  it('moves a selection by days without leaving the history', () => {
    expect(moveSpan(WEEK, -3, HISTORY)).toEqual({ from: '2026-12-16', to: '2026-12-22' });
    expect(moveSpan(WEEK, 3, HISTORY)).toEqual(WEEK);
    expect(moveSpan({ from: '2021-05-28', to: '2021-06-03' }, -30, HISTORY)).toEqual({ from: '2021-05-27', to: '2021-06-02' });
  });
  it('centres a selection on a day', () => {
    expect(centreOn('2026-06-15', 7, HISTORY)).toEqual({ from: '2026-06-12', to: '2026-06-18' });
    expect(centreOn('2026-12-25', 7, HISTORY)).toEqual(WEEK);
  });
  it('resizes from the end date', () => {
    expect(resizeSpan({ from: '2026-06-01', to: '2026-06-30' }, 7, HISTORY)).toEqual({ from: '2026-06-24', to: '2026-06-30' });
    expect(resizeSpan({ from: '2021-06-01', to: '2021-06-30' }, 90, HISTORY)).toEqual({ from: '2021-05-27', to: '2021-06-30' });
  });
});

describe('geometry', () => {
  it('maps days to pixels and back', () => {
    const view = { from: '2026-10-03', to: '2026-12-25' };       // 84 days on 840 px
    expect(xOf('2026-10-03', 840, view)).toBe(0);
    expect(xOf('2026-12-26', 840, view)).toBe(840);
    expect(dayAt(0, 840, view)).toBe('2026-10-03');
    expect(dayAt(839, 840, view)).toBe('2026-12-25');
    expect(dayAt(900, 840, view)).toBe('2026-12-25');
    expect(dayAt(-50, 840, view)).toBe('2026-10-03');
    expect(dayAt(10, 0, view)).toBe('2026-10-03');
  });
  it('finds each day again at its left edge', () => {
    const week = viewOf('2026-12-19', 7);
    const days = Array.from({ length: 7 }, (_, i) => addDays(week.from, i));
    expect(days.map((day) => dayAt(xOf(day, 320, week), 320, week))).toEqual(days);
  });
});

describe('labels', () => {
  it('labels a twelve-week view on the 1st and 15th', () => {
    expect(stripLabels({ from: '2026-10-03', to: '2026-12-25' }).map((l) => l.text))
      .toEqual(['Oct 15', 'Nov 1', 'Nov 15', 'Dec 1', 'Dec 15']);
  });
  it('labels a year view by month and marks the year', () => {
    const labels = stripLabels({ from: '2025-12-31', to: '2026-12-25' });
    expect(labels[0]).toEqual({ day: '2026-01-01', text: '2026', year: true });
    expect(labels[1]).toEqual({ day: '2026-02-01', text: 'Feb', year: false });
    expect(labels).toHaveLength(12);
  });
  it('switches to months above 120 days', () => {
    expect(texts('2026-01-01', 120)).toEqual(['2026', 'Jan 15', 'Feb 1', 'Feb 15', 'Mar 1', 'Mar 15', 'Apr 1', 'Apr 15']);
    expect(texts('2026-01-01', 121)).toEqual(['2026', 'Feb', 'Mar', 'Apr', 'May']);
  });
  it('switches to quarters above 400 days', () => {
    expect(texts('2025-01-01', 400)).toHaveLength(14);
    expect(texts('2025-01-01', 401)).toEqual(['2025', 'Apr', 'Jul', 'Oct', '2026']);
  });
  it('switches to years above 1200 days', () => {
    expect(texts('2022-01-01', 1200)).toHaveLength(14);
    expect(texts('2022-01-01', 1201)).toEqual(['2022', '2023', '2024', '2025']);
  });
  it('marks the start and every January in the history row', () => {
    expect(yearMarks(HISTORY).map((m) => m.text)).toEqual(['2021', '2022', '2023', '2024', '2025', '2026']);
    expect(yearMarks(HISTORY)[0].day).toBe('2021-05-27');
    expect(yearMarks(HISTORY)[1].day).toBe('2022-01-01');
  });
  it('marks a history that starts on January 1 once', () => {
    expect(yearMarks({ from: '2025-01-01', to: '2026-01-01' })).toEqual([
      { day: '2025-01-01', text: '2025' }, { day: '2026-01-01', text: '2026' }
    ]);
  });
});

describe('texts', () => {
  const today = '2026-12-25';
  it('writes spans with years only outside the current year', () => {
    expect(spanText({ from: '2026-11-26', to: today }, today)).toBe('Nov 26 – Dec 25');
    expect(spanText({ from: '2024-10-27', to: '2025-01-24' }, today)).toBe('Oct 27, 2024 – Jan 24, 2025');
    expect(ariaText({ from: '2026-11-26', to: today }, today)).toBe('Nov 26 to Dec 25, 30 days');
  });
  it('counts days in singular and plural', () => {
    expect([1, 2, 30].map(dayCount)).toEqual(['1 day', '2 days', '30 days']);
  });
  it('writes a single day once', () => {
    expect(spanText({ from: today, to: today }, today)).toBe('Dec 25');
    expect(ariaText({ from: today, to: today }, today)).toBe('Dec 25, 1 day');
    expect(spanText({ from: '2024-12-25', to: '2024-12-25' }, today)).toBe('Dec 25, 2024');
    expect(ariaText({ from: '2024-12-25', to: '2024-12-25' }, today)).toBe('Dec 25, 2024, 1 day');
  });
});

describe('edges', () => {
  it('smooths with a window cut at the ends', () => {
    expect(smooth([0, 0, 9, 0, 0], 1)).toEqual([0, 3, 3, 3, 0]);
    expect(smooth([], 2)).toEqual([]);
  });
  it('survives a history of three days', () => {
    const tiny = { from: '2026-12-23', to: '2026-12-25' };
    expect(centreView(tiny, viewLength(7, 3), tiny)).toEqual(tiny);
    expect(moveSpan(tiny, -1, tiny)).toEqual(tiny);
  });
});
