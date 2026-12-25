import { describe, it, expect } from 'vitest';
import { addDays } from './days';
import {
  smooth, viewLength, centreView, keepInside, moveSpan, centreOn, resizeSpan, xOf, dayAt,
  stripLabels, yearMarks, spacedLabels, spanText, ariaText, dayCount, followView, dragSpan, panView,
  windowBox, areaPath, stripRow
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
  it('stays where it is while its length fits, and centres when the length changes', () => {
    const june = { from: '2024-06-01', to: '2024-06-07' };
    const view = viewOf('2024-05-20', 84);
    expect(followView(view, june, HISTORY)).toEqual(view);
    expect(followView(null, june, HISTORY)).toEqual(centreView(june, 84, HISTORY));
    expect(followView(viewOf('2024-05-20', 360), june, HISTORY)).toEqual(centreView(june, 84, HISTORY));
  });
  it('stays inside a history that changes its length', () => {
    const shorter = { from: '2026-10-20', to: '2026-12-24' };
    expect(followView(viewOf('2026-10-03', 84), { from: '2026-12-18', to: '2026-12-24' }, shorter)).toEqual(shorter);
    const longer = { ...HISTORY, to: '2026-12-26' };
    expect(followView(viewOf('2026-10-03', 84), { from: '2026-12-20', to: '2026-12-26' }, longer))
      .toEqual({ from: '2026-10-04', to: '2026-12-26' });
  });
  it('pans by one day, by more in views over 400 days, and stops at the ends', () => {
    expect(panView(viewOf('2024-01-10', 400), -1, HISTORY)).toEqual(viewOf('2024-01-09', 400));
    expect(panView(viewOf('2022-01-10', 1080), 1, HISTORY)).toEqual(viewOf('2022-01-13', 1080));
    expect(panView(viewOf('2021-05-28', 1080), -1, HISTORY)).toEqual(viewOf('2021-05-27', 1080));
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
  it('drags by whole days, back to the start, and not out of the view', () => {
    const view = viewOf('2026-10-03', 84);                       // 10 px per day
    const drag = (dx: number) => dragSpan(WEEK, view, view, dx, 840);
    expect(drag(-14)).toEqual({ from: '2026-12-18', to: '2026-12-24' });
    expect(drag(-16)).toEqual({ from: '2026-12-17', to: '2026-12-23' });
    expect(drag(0)).toEqual(WEEK);
    expect(drag(-5000)).toEqual({ from: '2026-10-03', to: '2026-10-09' });
    expect(dragSpan(WEEK, view, view, -100, 0)).toEqual(WEEK);
  });
  it('carries a dragged selection along with a panned view', () => {
    const start = viewOf('2026-10-03', 84);
    expect(dragSpan(WEEK, start, viewOf('2026-09-23', 84), 0, 840)).toEqual({ from: '2026-12-09', to: '2026-12-15' });
  });
  it('draws the window over its days', () => {
    expect(windowBox(WEEK, 840, viewOf('2026-10-03', 84))).toEqual({ left: 770, width: 70 });
  });
  it('keeps a narrow window wide enough to grab, centred on its place', () => {
    const box = windowBox({ from: '2024-07-02', to: '2024-07-02' }, 365, viewOf('2024-01-01', 365));
    expect(box).toEqual({ left: 183.5 - 7, width: 14 });
  });
});

describe('area', () => {
  it('draws smoothed counts on an axis of days', () => {
    expect(areaPath([0, 10], 1, 10, 36)).toBe('M0,18.5 L0.5,18.5 L1.5,18.5 L2,18.5 L2,36 L0,36 Z');
  });
  it('averages steps and ends on the last day', () => {
    expect(areaPath([10, 10, 10, 10, 10], 2, 10, 36)).toBe('M0,2 L1,2 L3,2 L4.5,2 L5,2 L5,36 L0,36 Z');
  });
  it('draws a flat line without listens', () => {
    expect(areaPath([0], 1, 0, 36)).toBe('M0,35 L0.5,35 L1,35 L1,36 L0,36 Z');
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
      { day: '2025-01-01', text: '2025', year: true }, { day: '2026-01-01', text: '2026', year: true }
    ]);
  });
  it('drops labels that would collide and keeps the years', () => {
    const view = viewOf('2025-07-01', 400);
    const shown = spacedLabels(stripLabels(view), 200, view);
    expect(shown.map((l) => l.text)).toEqual(['Jul', 'Sep', 'Nov', '2026', 'Mar', 'May']);
  });
  it('drops the start year when January follows within days', () => {
    const history = { from: '2021-12-28', to: '2026-12-25' };
    expect(spacedLabels(yearMarks(history), 320, history).map((l) => l.text))
      .toEqual(['2022', '2023', '2024', '2025', '2026']);
  });
  it('drops a month that would run past the end, and all labels without a width', () => {
    const view = viewOf('2026-09-10', 84);
    expect(spacedLabels(stripLabels(view), 320, view).map((l) => l.text)).toEqual(['Sep 15', 'Oct 1', 'Oct 15', 'Nov 1', 'Nov 15']);
    expect(spacedLabels(stripLabels(view), 0, view)).toEqual([]);
  });
  it.each([
    ['2027-01-01', 332, ['2021', '2022', '2023', '2024', '2025', '2027']],
    ['2027-01-10', 332, ['2021', '2022', '2023', '2024', '2025', '2027']],
    ['2027-02-20', 332, ['2021', '2022', '2023', '2024', '2025', '2027']],
    ['2027-01-10', 800, ['2021', '2022', '2023', '2024', '2025', '2026', '2027']],
    ['2027-02-20', 800, ['2021', '2022', '2023', '2024', '2025', '2026', '2027']]
  ])('sets the current year before its tick in a history that ends on %s, on %i px', (to, width, texts) => {
    const history = { from: '2021-05-27', to };
    const shown = spacedLabels(yearMarks(history), width, history, 5);
    expect(shown.map((l) => l.text)).toEqual(texts);
    expect(shown.filter((l) => l.before).map((l) => l.text)).toEqual(['2027']);
    const current = shown.at(-1)!;
    expect(current.x).toBe(xOf('2027-01-01', width, history));
    expect(current.end).toBe(current.x - 5);
    shown.slice(1).forEach((label, i) => expect(label.start - shown[i].end).toBeGreaterThanOrEqual(4));
  });
  it('sets a year after its tick as soon as it fits', () => {
    const history = { from: '2021-05-27', to: '2027-07-31' };
    expect(spacedLabels(yearMarks(history), 332, history).at(-1)).toMatchObject({ text: '2027', before: false });
  });
  it('drops the neighbour that the current year would touch', () => {
    const history = { from: '2015-05-27', to: '2027-01-10' };
    const shown = spacedLabels(yearMarks(history), 332, history).map((l) => l.text);
    expect(shown.at(-1)).toBe('2027');
    expect(shown).not.toContain('2026');
    const view = viewOf('2026-10-12', 82);
    expect(spacedLabels(stripLabels(view), 300, view).map((l) => l.text)).toEqual(['Oct 15', 'Nov 1', 'Nov 15', 'Dec 1', '2027']);
  });
  it.each([84, 120, 360, 400, 1080, 1200, 2039])('leaves room between labels in a view of %i days on 320 px', (days) => {
    const view = viewOf('2021-05-27', days);
    const shown = spacedLabels(stripLabels(view), 320, view);
    expect(shown.length).toBeGreaterThan(1);
    shown.slice(1).forEach((label, i) => {
      expect(label.x - shown[i].x).toBeGreaterThan(shown[i].text.length * 6);
    });
  });
});

describe('a year of the history row above the same year', () => {
  const rows = (history: { from: string; to: string }, view = history, width = 720) => {
    const upper = spacedLabels(yearMarks(history), width, history, 5);
    return { upper, lower: stripRow(view, width, upper) };
  };
  const textsOf = (labels: { text: string }[]) => labels.map((l) => l.text);

  it('reads as its month below', () => {
    const { upper, lower } = rows({ from: '2026-01-01', to: '2026-12-25' });
    expect(textsOf(upper)).toEqual(['2026']);
    expect(lower[0]).toMatchObject({ day: '2026-01-01', text: 'Jan', year: false, before: false });
    expect(textsOf(lower)).not.toContain('2026');
  });

  it('reads as the 1st in a view of at most 120 days', () => {
    const { lower } = rows({ from: '2026-01-01', to: '2026-04-30' });
    expect(lower[0]).toMatchObject({ text: 'Jan 1', year: false });
  });

  it('also gives way at the right edge, where both years are set before their day', () => {
    const history = { from: '2026-01-01', to: '2027-01-10' };
    const { upper, lower } = rows(history);
    expect(upper.at(-1)).toMatchObject({ text: '2027', before: true });
    expect(lower.at(-1)).toMatchObject({ day: '2027-01-01', text: 'Jan', year: false, before: false });
    expect(textsOf(lower)).not.toContain('2027');
  });

  it('stays a year when the two are apart', () => {
    const history = { from: '2023-03-01', to: '2026-12-25' };
    const { upper, lower } = rows(history, { from: '2025-12-26', to: '2026-12-25' });
    expect(textsOf(upper)).toContain('2026');
    expect(lower[0]).toMatchObject({ text: '2026', year: true });
  });

  it('stays a year under a different year', () => {
    const history = { from: '2025-12-01', to: '2025-12-25' };
    const upper = spacedLabels(yearMarks(history), 720, history, 5);
    expect(stripRow({ from: '2026-01-01', to: '2026-12-25' }, 720, upper)[0].text).toBe('2026');
  });

  it('stays in a view of over 1200 days, which labels years only', () => {
    const { lower } = rows({ from: '2022-01-01', to: '2026-12-25' });
    expect(textsOf(lower)).toEqual(['2022', '2023', '2024', '2025', '2026']);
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
