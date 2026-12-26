import type { MetricPoint } from '#lib/api/client.ts';
import { localDate, type Span } from '#lib/days.ts';
import { formatPeriod } from '#lib/format.ts';
import { hourText, metricText } from '#lib/overview.ts';
import { fillBuckets, ridgeSource, ridgeSpan } from '#lib/periods.ts';
import type { HistoryState } from '#lib/stores/history.ts';
import { selectionSpan, type RangeSel } from '#lib/stores/range.ts';
import type { PageQuery, SharedRange, SharedScope } from '#lib/stores/sharedRange.ts';

/** What a page asked for, kept with the answer. */
export type Asked = {
  token?: string; query: PageQuery; sel: RangeSel; tz: string; now: Date;
  scope: SharedScope | null;
};

/** What may arrive after the data: the scope of a share, or the history. */
export type Late = { scope: SharedScope | null; history: HistoryState };

export type Limits = { bounds?: Span; tz: string };

/** A share is a selection like any other: its narrowed range, or all of its scope. */
export function sharedSel(narrowed: SharedRange | null): RangeSel {
  return narrowed ? { kind: 'custom', ...narrowed } : { kind: 'rolling', key: 'all' };
}

/** What can be selected, and the timezone of its days. */
export function limitsOf({ token, scope, tz, now }: Asked, late: Late): Limits {
  if (token != null) {
    const known = scope ?? late.scope;
    return known ? { bounds: known.span, tz: known.tz } : { tz };
  }
  if (late.history.state !== 'ready') return { tz };
  return { bounds: { from: late.history.span.from, to: localDate(now, tz) }, tz };
}

/** The selected days, also those to come; null without bounds. */
export function askedSpan({ sel, now }: Asked, { bounds, tz }: Limits): Span | null {
  return bounds ? selectionSpan(sel, tz, now, bounds) : null;
}

/** The selected days up to today; null for all time without bounds. */
export function ridgeDays({ sel, now }: Asked, { bounds, tz }: Limits): Span | null {
  return ridgeSpan(sel, tz, now, bounds);
}

const hull = (points: MetricPoint[]): Span | null =>
  points.length
    ? { from: points[0].period.slice(0, 10), to: points[points.length - 1].period.slice(0, 10) }
    : null;

/** Null when the ridge is drawn from the clock. */
export function ridgeBuckets(
  points: MetricPoint[], asked: Asked, limits: Limits
): MetricPoint[] | null {
  const { bucket } = asked.query;
  const span = ridgeDays(asked, limits) ?? hull(points);
  return span && ridgeSource(span, bucket) === 'buckets' ? fillBuckets(points, bucket, span) : null;
}

/** The ridge of plain listens: per bucket, or by hour when the range is too short for buckets. */
export function listensRidge(
  points: MetricPoint[], hours: number[] | null, asked: Asked, limits: Limits
): { series: number[]; tip?: (i: number) => { label: string; value: string } } {
  const buckets = ridgeBuckets(points, asked, limits);
  const series = buckets ? buckets.map((p) => p.listens) : hours;
  if (!series) return { series: [] };
  return {
    series,
    tip: (i) => ({
      label: buckets ? formatPeriod(buckets[i].period, asked.query.bucket) : hourText(i),
      value: metricText('listens', series[i])
    })
  };
}
