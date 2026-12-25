import {
  addDays, clampSpan, diffDays, fmtYmd, lastDays, parseYmd, spanDays, type Span
} from '#lib/days.ts';

export function smooth(values: number[], radius: number): number[] {
  return values.map((_, i) => {
    const near = values.slice(Math.max(0, i - radius), i + radius + 1);
    return near.reduce((sum, v) => sum + v, 0) / near.length;
  });
}

export function viewLength(selDays: number, historyDays: number): number {
  return Math.min(historyDays, Math.max(84, 12 * selDays));
}

function fit(from: string, length: number, history: Span): Span {
  const days = Math.min(length, spanDays(history));
  const latest = addDays(history.to, 1 - days);
  const start = from < history.from ? history.from : from > latest ? latest : from;
  return { from: start, to: addDays(start, days - 1) };
}

export function centreOn(day: string, length: number, history: Span): Span {
  return fit(addDays(day, -Math.floor((length - 1) / 2)), length, history);
}

export function centreView(sel: Span, length: number, history: Span): Span {
  return centreOn(addDays(sel.from, Math.floor((spanDays(sel) - 1) / 2)), length, history);
}

export function keepInside(view: Span, sel: Span, history: Span): Span {
  const length = spanDays(view);
  let from = sel.to > view.to ? addDays(sel.to, 1 - length) : view.from;
  if (sel.from < from) from = sel.from;
  return fit(from, length, history);
}

export function followView(view: Span | null, sel: Span, history: Span): Span {
  const length = viewLength(spanDays(sel), spanDays(history));
  return view && spanDays(view) === length
    ? keepInside(view, sel, history)
    : centreView(sel, length, history);
}

export function panView(view: Span, direction: number, history: Span): Span {
  return moveSpan(view, direction * Math.ceil(spanDays(view) / 400), history);
}

export function moveSpan(sel: Span, delta: number, history: Span): Span {
  return fit(addDays(sel.from, delta), spanDays(sel), history);
}

export function resizeSpan(sel: Span, days: number, history: Span): Span {
  return clampSpan(lastDays(days, sel.to), history);
}

export function xOf(day: string, width: number, view: Span): number {
  return (diffDays(view.from, day) / spanDays(view)) * width;
}

export function dayAt(x: number, width: number, view: Span): string {
  if (width <= 0) return view.from;
  const days = spanDays(view);
  // The tolerance absorbs rounding, so the left edge that xOf returns maps back to its own day.
  const index = Math.floor((x * days) / width + 1e-9);
  return addDays(view.from, Math.min(days - 1, Math.max(0, index)));
}

/** `sel` as grabbed in `grabbedIn`, after the pointer moved by `dx` and the view panned to `view`. */
export function dragSpan(sel: Span, grabbedIn: Span, view: Span, dx: number, width: number): Span {
  if (width <= 0) return sel;
  const moved = Math.round((dx / width) * spanDays(view));
  return moveSpan(sel, diffDays(grabbedIn.from, view.from) + moved, view);
}

const MIN_WINDOW = 14;

export function windowBox(sel: Span, width: number, view: Span): { left: number; width: number } {
  const left = xOf(sel.from, width, view);
  const days = xOf(addDays(sel.to, 1), width, view) - left;
  const drawn = Math.max(MIN_WINDOW, days);
  return { left: left + (days - drawn) / 2, width: drawn };
}

/** One x unit is one day, so a view is a horizontal cut out of the same path. */
export function areaPath(counts: number[], step: number, max: number, height: number): string {
  const starts = Array.from({ length: Math.ceil(counts.length / step) }, (_, i) => i * step);
  const averages = starts.map((start) => {
    const days = counts.slice(start, start + step);
    return days.reduce((sum, v) => sum + v, 0) / days.length;
  });
  const ys = smooth(averages, 2).map((v) => {
    const share = max > 0 ? Math.min(1, v / max) : 0;
    return +(height - 1 - share * (height - 3)).toFixed(2);
  });
  const end = counts.length;
  const points = starts.map((start, i) => `${(start + Math.min(end, start + step)) / 2},${ys[i]}`);
  return `M0,${ys[0]} L${points.join(' L')} L${end},${ys.at(-1)} L${end},${height} L0,${height} Z`;
}

function formatter(options: Intl.DateTimeFormatOptions): (day: string) => string {
  const format = new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', ...options });
  return (day) => format.format(Date.parse(day));
}

const monthName = formatter({ month: 'short' });
const monthDay = formatter({ month: 'short', day: 'numeric' });
export const fullDate = formatter({ month: 'short', day: 'numeric', year: 'numeric' });

export type Label = { day: string; text: string; year: boolean };

function monthText(day: string, viewDays: number): string {
  return viewDays <= 120 ? monthDay(day) : monthName(day);
}

export function stripLabels(view: Span): Label[] {
  const days = spanDays(view);
  const monthStep = days <= 400 ? 1 : days <= 1200 ? 3 : 12;
  const daysOfMonth = days <= 120 ? [1, 15] : [1];
  const [fromYear] = parseYmd(view.from);
  const labels: Label[] = [];
  for (let month = 1; fmtYmd(fromYear, month, 1) <= view.to; month += monthStep) {
    for (const dayOfMonth of daysOfMonth) {
      const day = fmtYmd(fromYear, month, dayOfMonth);
      if (day < view.from || day > view.to) continue;
      const year = day.endsWith('-01-01');
      const text = year ? day.slice(0, 4) : monthText(day, days);
      labels.push({ day, text, year });
    }
  }
  return labels;
}

export function yearMarks(history: Span): Label[] {
  const [first] = parseYmd(history.from);
  const [last] = parseYmd(history.to);
  const januaries = Array.from({ length: last - first }, (_, i) => fmtYmd(first + i + 1, 1, 1));
  return [history.from, ...januaries].map((day) => ({
    day, text: day.slice(0, 4), year: day.endsWith('-01-01')
  }));
}

// JetBrains Mono is 0.6 em wide, and the labels are set at 10 px or less.
const CHAR = 6;
const LABEL_GAP = 4;

/** `x` is the day itself; the text covers `start` to `end`, left of the day when `before` is set. */
export type PlacedLabel = Label & { x: number; start: number; end: number; before: boolean };

function placeLabel(label: Label, width: number, view: Span, pad: number): PlacedLabel {
  const x = xOf(label.day, width, view);
  const length = label.text.length * CHAR;
  const before = label.year && x + pad + length > width;
  const start = before ? x - pad - length : x + pad;
  return { ...label, x, before, start, end: start + length };
}

/**
 * The labels that fit next to each other on `width` px, with `pad` px between a day and its text.
 * The latest year goes first, then the other years.
 */
export function spacedLabels(labels: Label[], width: number, view: Span, pad = 0): PlacedLabel[] {
  const all = labels.map((label) => placeLabel(label, width, view, pad));
  const placed: PlacedLabel[] = [];
  for (const next of [
    ...all.filter((l) => l.before).reverse(),
    ...all.filter((l) => l.year && !l.before),
    ...all.filter((l) => !l.year)
  ]) {
    if (next.start < 0 || next.end > width) continue;
    const free = placed.every((p) => next.start >= p.end + LABEL_GAP || p.start >= next.end + LABEL_GAP);
    if (free) placed.push(next);
  }
  return placed.sort((a, b) => a.x - b.x);
}

/** The strip's labels; a year right under the same year in `above` reads as its month. */
export function stripRow(view: Span, width: number, above: PlacedLabel[]): PlacedLabel[] {
  const days = spanDays(view);
  const labels = stripLabels(view).map((label) => {
    // Views over 1200 days label years only, so there is no month to fall back to.
    if (!label.year || days > 1200) return label;
    const own = placeLabel(label, width, view, 0);
    const repeated = above.some((a) => a.text === own.text && a.start < own.end && own.start < a.end);
    return repeated ? { ...label, text: monthText(label.day, days), year: false } : label;
  });
  return spacedLabels(labels, width, view);
}

function dates(span: Span, today: string, separator: string): string {
  const thisYear = today.slice(0, 4);
  const withYear = !span.from.startsWith(thisYear) || !span.to.startsWith(thisYear);
  const text = withYear ? fullDate : monthDay;
  return span.from === span.to ? text(span.from) : `${text(span.from)}${separator}${text(span.to)}`;
}

export function spanText(span: Span, today: string): string {
  return dates(span, today, ' – ');
}

export function dayCount(days: number): string {
  return `${days} ${days === 1 ? 'day' : 'days'}`;
}

export function ariaText(span: Span, today: string): string {
  return `${dates(span, today, ' to ')}, ${dayCount(spanDays(span))}`;
}
