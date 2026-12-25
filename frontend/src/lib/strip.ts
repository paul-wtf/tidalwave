import { addDays, clampSpan, diffDays, fmtYmd, parseYmd, spanDays, type Span } from '#lib/days.ts';

export function smooth(values: number[], radius: number): number[] {
  return values.map((_, i) => {
    const near = values.slice(Math.max(0, i - radius), i + radius + 1);
    return near.reduce((sum, v) => sum + v, 0) / near.length;
  });
}

export function viewLength(selDays: number, historyDays: number): number {
  return Math.min(historyDays, Math.max(84, 12 * selDays));
}

/** A span of `length` days starting as close to `from` as the history allows. */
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

export function moveSpan(sel: Span, delta: number, history: Span): Span {
  return fit(addDays(sel.from, delta), spanDays(sel), history);
}

export function resizeSpan(sel: Span, days: number, history: Span): Span {
  return clampSpan({ from: addDays(sel.to, 1 - days), to: sel.to }, history);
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

function formatter(options: Intl.DateTimeFormatOptions): (day: string) => string {
  const format = new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', ...options });
  return (day) => format.format(Date.parse(day));
}

const monthName = formatter({ month: 'short' });
const monthDay = formatter({ month: 'short', day: 'numeric' });
export const fullDate = formatter({ month: 'short', day: 'numeric', year: 'numeric' });

export function stripLabels(view: Span): { day: string; text: string; year: boolean }[] {
  const days = spanDays(view);
  const monthStep = days <= 400 ? 1 : days <= 1200 ? 3 : 12;
  const daysOfMonth = days <= 120 ? [1, 15] : [1];
  const [fromYear] = parseYmd(view.from);
  const labels: { day: string; text: string; year: boolean }[] = [];
  for (let month = 1; fmtYmd(fromYear, month, 1) <= view.to; month += monthStep) {
    for (const dayOfMonth of daysOfMonth) {
      const day = fmtYmd(fromYear, month, dayOfMonth);
      if (day < view.from || day > view.to) continue;
      const year = day.endsWith('-01-01');
      const text = year ? day.slice(0, 4) : days <= 120 ? monthDay(day) : monthName(day);
      labels.push({ day, text, year });
    }
  }
  return labels;
}

export function yearMarks(history: Span): { day: string; text: string }[] {
  const [first] = parseYmd(history.from);
  const [last] = parseYmd(history.to);
  const januaries = Array.from({ length: last - first }, (_, i) => fmtYmd(first + i + 1, 1, 1));
  return [history.from, ...januaries].map((day) => ({ day, text: day.slice(0, 4) }));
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

export function ariaText(span: Span, today: string): string {
  const days = spanDays(span);
  return `${dates(span, today, ' to ')}, ${days} ${days === 1 ? 'day' : 'days'}`;
}
