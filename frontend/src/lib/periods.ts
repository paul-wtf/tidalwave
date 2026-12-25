import type { Bucket, MetricPoint, StatsParams } from '#lib/api/client.ts';
import { addDays, localDate, parseYmd, spanDays, type Span } from '#lib/days.ts';
import {
  calendarSpan, monthStart, namedSpan, selectionSpan, weekStart, type CalendarKey, type RangeSel
} from '#lib/stores/range.ts';
import { dayCount } from '#lib/strip.ts';

function unitsBefore(key: CalendarKey, today: string): [StatsParams, StatsParams] {
  const { start, end, calendar } = calendarSpan(key, today);
  const months = calendar === 'year' ? 12 : 1;
  const unitStart = (back: number) =>
    calendar === 'week' ? addDays(start, -7 * back) : monthStart(start, -months * back);
  /** The day after the same date in an earlier unit, or the end of its month if that is shorter. */
  const afterToday = (back: number) => {
    if (calendar === 'week') return addDays(today, 1 - 7 * back);
    const month = monthStart(today, -months * back);
    const cut = addDays(month, parseYmd(today)[2]);
    const next = monthStart(month, 1);
    return cut < next ? cut : next;
  };
  const before = (back: number): StatsParams =>
    ({ start: unitStart(back), end: end ? unitStart(back - 1) : afterToday(back) });
  return [before(1), before(2)];
}

/**
 * The days the ridge shows; null for all time without `bounds`. A range that ends in the future ends
 * today here, because the API compares only the days that have passed.
 */
export function ridgeSpan(sel: RangeSel, tz: string, now: Date, bounds?: Span): Span | null {
  const span = bounds ? selectionSpan(sel, tz, now, bounds) : namedSpan(sel, tz, now);
  const today = localDate(now, tz);
  return span && span.from <= today && today < span.to ? { from: span.from, to: today } : span;
}

/** The nearer period first, each with an exclusive end. */
export function previousBounds(
  sel: RangeSel, tz: string, now: Date
): [StatsParams, StatsParams] | null {
  if (sel.kind === 'calendar') return unitsBefore(sel.key, localDate(now, tz));
  // The last 24 hours are drawn from the clock, which has no days to shift.
  if (sel.kind === 'rolling' && (sel.key === 'all' || sel.key === '24h')) return null;
  const span = ridgeSpan(sel, tz, now)!;
  if (span.from > localDate(now, tz)) return null;
  const days = spanDays(span);
  const before = (back: number): StatsParams => ({
    start: addDays(span.from, -back * days),
    end: addDays(span.from, -(back - 1) * days)
  });
  return [before(1), before(2)];
}

export function previousLabel(sel: RangeSel, tz: string, now: Date): string | undefined {
  if (sel.kind === 'calendar') return `previous ${calendarSpan(sel.key, localDate(now, tz)).calendar}`;
  const span = ridgeSpan(sel, tz, now);
  return span ? `previous ${dayCount(spanDays(span))}` : undefined;
}

/** Fewer than three buckets make no ridge. */
export function ridgeSource(span: Span | null, bucket: Bucket): 'buckets' | 'clock' {
  return span && bucketStarts(bucket, span).length >= 3 ? 'buckets' : 'clock';
}

function bucketStarts(bucket: Bucket, span: Span): string[] {
  const first = {
    day: span.from, week: weekStart(span.from), month: monthStart(span.from)
  }[bucket];
  const next = (day: string) =>
    bucket === 'month' ? monthStart(day, 1) : addDays(day, bucket === 'week' ? 7 : 1);
  const starts: string[] = [];
  for (let day = first; day <= span.to; day = next(day)) starts.push(day);
  return starts;
}

/** The API leaves out buckets without listens. */
export function fillBuckets(points: MetricPoint[], bucket: Bucket, span: Span): MetricPoint[] {
  const byPeriod = new Map(points.map((p) => [p.period, p]));
  return bucketStarts(bucket, span).map((day) => {
    const period = `${day}T00:00:00`;
    return byPeriod.get(period) ?? { period, listens: 0, artists: 0, albums: 0, seconds: 0 };
  });
}
