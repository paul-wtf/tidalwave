import type { Bucket, MetricPoint, StatsParams } from '#lib/api/client.ts';
import { addDays, diffDays, localDate, spanDays, type Span } from '#lib/days.ts';
import {
  calendarSpan, monthStart, namedSpan, selectionSpan, weekStart, yearStart,
  type CalendarKey, type RangeSel
} from '#lib/stores/range.ts';
import { dayCount } from '#lib/strip.ts';

function unitsBefore(key: CalendarKey, today: string): [StatsParams, StatsParams] {
  const { start, end, calendar } = calendarSpan(key, today);
  const unitStart = (back: number) => {
    if (calendar === 'week') return addDays(start, -7 * back);
    return calendar === 'month' ? monthStart(start, -back) : yearStart(start, -back);
  };
  const elapsed = diffDays(start, today) + 1;
  const before = (back: number): StatsParams => {
    const from = unitStart(back);
    const next = unitStart(back - 1);
    if (end) return { start: from, end: next };
    const cut = addDays(from, elapsed);
    return { start: from, end: cut < next ? cut : next };
  };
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

export function ridgeSource(
  sel: RangeSel, tz: string, now: Date, history?: Span
): 'buckets' | 'clock' {
  const span = ridgeSpan(sel, tz, now, history);
  return span && spanDays(span) <= 2 ? 'clock' : 'buckets';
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
