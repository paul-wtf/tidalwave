import type { Bucket } from '#lib/api/client.ts';
import { addDays, diffDays, type Span } from '#lib/days.ts';
import { formatCount, formatDuration, weekdayName } from '#lib/format.ts';
import { peakIndex } from '#lib/ridge.ts';
import { monthStart, weekStart } from '#lib/stores/range.ts';
import { spanText } from '#lib/strip.ts';

export type SentencePart = { text: string; strong?: boolean; href?: string; tone?: 'up' | 'down' };
export type Metric = 'listens' | 'seconds' | 'artists';

export const WEEKDAYS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];

export function hourText(hour: number): string {
  return `${hour % 12 || 12} ${hour < 12 ? 'am' : 'pm'}`;
}

export function overviewSentence(
  weekdays: number[], hours: number[], topArtist: string | null, total: number
): SentencePart[] {
  if (total === 0) return [{ text: 'Nothing played in this range.' }];
  const day = peakIndex(weekdays);
  const hour = peakIndex(hours);
  const when: SentencePart[] = [];
  if (day !== null) when.push({ text: `${WEEKDAYS[day]}s`, strong: true });
  if (hour !== null) {
    when.push({ text: day === null ? 'around ' : ', around ' }, { text: hourText(hour), strong: true });
  }
  const whom = topArtist ? [{ text: topArtist, strong: true }] : [];
  return [when, whom]
    .filter((clause) => clause.length > 0)
    .flatMap((clause, i) => [{ text: i ? ' Mostly ' : 'Mostly ' }, ...clause, { text: '.' }]);
}

export function sentenceText(parts: SentencePart[]): string {
  return parts.map((p) => p.text).join('');
}

const NOUNS = { listens: 'song', artists: 'artist' };

export function headline(metric: Metric, value: number): { statement: string; unit: string } {
  if (metric === 'seconds') return { statement: formatDuration(value), unit: 'listened' };
  return { statement: formatCount(value), unit: `${NOUNS[metric]}${value === 1 ? '' : 's'}` };
}

export function metricText(metric: Metric, value: number): string {
  const { statement, unit } = headline(metric, value);
  return metric === 'seconds' ? statement : `${statement} ${unit}`;
}

export function durationNote(listens: number, seconds: number, unknown = 0): string | null {
  if (listens > 0 && seconds === 0) return 'resolving the durations of these listens…';
  return unknown > 0
    ? `${formatCount(unknown)} ${unknown === 1 ? 'listen' : 'listens'} without a known length`
    : null;
}

export function changePart(current: number, previous: number | undefined): SentencePart | null {
  if (!previous) return null;
  const percent = Math.round(((current - previous) / previous) * 100);
  const against = '\u00a0%\u00a0vs.\u00a0previous';
  if (percent === 0) return { text: `±0${against}` };
  return percent > 0
    ? { text: `+${percent}${against}`, tone: 'up' }
    : { text: `−${-percent}${against}`, tone: 'down' };
}

function bucketText(period: string, bucket: Bucket | 'hour', today?: string): string {
  if (bucket === 'hour') return hourText(Number(period));
  const from = period.slice(0, 10);
  const to = {
    day: from, week: addDays(from, 6), month: addDays(monthStart(from, 1), -1)
  }[bucket];
  const dates = spanText({ from, to }, today ?? from);
  return bucket === 'day' ? `${weekdayName(diffDays(weekStart(from), from))}, ${dates}` : dates;
}

export function busiestLabel(
  period: string, bucket: Bucket | 'hour', value: number, metric: Metric, today?: string
): { label: string; text: string } {
  return {
    label: bucketText(period, bucket, today),
    text: `busiest ${bucket} · ${metricText(metric, value)}`
  };
}

export function headSide(values: number[]): 'left' | 'right' {
  const peak = peakIndex(values);
  return peak !== null && peak < (values.length - 1) / 2 ? 'right' : 'left';
}

export function quietStretch(hours: number[]): number {
  const at = (i: number) => hours[i % hours.length];
  const totals = hours.map((_, i) => at(i) + at(i + 1) + at(i + 2));
  return totals.indexOf(Math.min(...totals));
}

export function eyebrow(prefix: string, span: Span | null, today: string): string {
  return (span ? `${prefix} · ${spanText(span, today)}` : prefix).toLowerCase();
}
