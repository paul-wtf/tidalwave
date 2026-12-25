import { describe, expect, it } from 'vitest';
import type { MetricPoint } from '#lib/api/client.ts';
import type { Span } from './days';
import { fillBuckets, previousBounds, previousLabel, ridgeSource, ridgeSpan } from './periods';
import type { RangeSel } from './stores/range';

const at = (iso: string) => new Date(iso);
const XMAS = at('2026-12-25T12:00:00Z'); // a Friday

describe('previousBounds', () => {
  const prev = (sel: RangeSel, now = XMAS) => previousBounds(sel, 'UTC', now);

  it('rolling and custom ranges take the spans directly before', () => {
    expect(prev({ kind: 'rolling', key: '30d' })).toEqual([
      { start: '2026-10-27', end: '2026-11-26' }, { start: '2026-09-27', end: '2026-10-27' }]);
    expect(prev({ kind: 'custom', from: '2026-06-01', to: '2026-06-30' })).toEqual([
      { start: '2026-05-02', end: '2026-06-01' }, { start: '2026-04-02', end: '2026-05-02' }]);
  });

  it('a custom range that ends in the future takes as many days as have passed', () => {
    expect(prev({ kind: 'custom', from: '2026-12-01', to: '2026-12-31' })).toEqual([
      { start: '2026-11-06', end: '2026-12-01' }, { start: '2026-10-12', end: '2026-11-06' }]);
  });

  it('a range that has not begun has no previous period', () => {
    expect(prev({ kind: 'custom', from: '2026-12-26', to: '2026-12-31' })).toBeNull();
  });

  it('a completed calendar unit takes the units before', () => {
    expect(prev({ kind: 'calendar', key: 'last_week' })).toEqual([
      { start: '2026-12-07', end: '2026-12-14' }, { start: '2026-11-30', end: '2026-12-07' }]);
    expect(prev({ kind: 'calendar', key: 'last_month' })).toEqual([
      { start: '2026-10-01', end: '2026-11-01' }, { start: '2026-09-01', end: '2026-10-01' }]);
    expect(prev({ kind: 'calendar', key: 'last_year' })).toEqual([
      { start: '2024-01-01', end: '2025-01-01' }, { start: '2023-01-01', end: '2024-01-01' }]);
  });

  it('a unit in progress compares its elapsed days', () => {
    expect(prev({ kind: 'calendar', key: 'this_month' })).toEqual([
      { start: '2026-11-01', end: '2026-11-26' }, { start: '2026-10-01', end: '2026-10-26' }]);
    expect(prev({ kind: 'calendar', key: 'this_week' })).toEqual([
      { start: '2026-12-14', end: '2026-12-19' }, { start: '2026-12-07', end: '2026-12-12' }]);
    expect(prev({ kind: 'calendar', key: 'this_year' }, at('2026-02-10T12:00:00Z'))).toEqual([
      { start: '2025-01-01', end: '2025-02-11' }, { start: '2024-01-01', end: '2024-02-11' }]);
  });

  it('cuts the elapsed days at the end of a shorter unit', () => {
    expect(prev({ kind: 'calendar', key: 'this_month' }, at('2026-03-31T12:00:00Z'))).toEqual([
      { start: '2026-02-01', end: '2026-03-01' }, { start: '2026-01-01', end: '2026-02-01' }]);
  });

  it('ends this year on the same date in the years before, also around a leap day', () => {
    const ends = (day: string) =>
      prev({ kind: 'calendar', key: 'this_year' }, at(`${day}T12:00:00Z`))!.map((p) => p.end);
    expect(ends('2028-03-10')).toEqual(['2027-03-11', '2026-03-11']);
    expect(ends('2028-02-29')).toEqual(['2027-03-01', '2026-03-01']);
    expect(ends('2029-03-10')).toEqual(['2028-03-11', '2027-03-11']);
    expect(ends('2028-12-31')).toEqual(['2028-01-01', '2027-01-01']);
  });

  it('counts from the local day', () => {
    expect(previousBounds(
      { kind: 'rolling', key: '7d' }, 'Pacific/Auckland', XMAS
    )![0]).toEqual({ start: '2026-12-13', end: '2026-12-20' });
  });

  it('has no previous period for all time and for 24 hours', () => {
    expect(prev({ kind: 'rolling', key: 'all' })).toBeNull();
    expect(prev({ kind: 'rolling', key: '24h' })).toBeNull();
  });
});

it('names the period before by its length or its calendar unit', () => {
  const label = (sel: RangeSel) => previousLabel(sel, 'UTC', XMAS);
  expect(label({ kind: 'rolling', key: '30d' })).toBe('previous 30 days');
  expect(label({ kind: 'rolling', key: '365d' })).toBe('previous 365 days');
  expect(label({ kind: 'custom', from: '2026-06-01', to: '2026-06-12' })).toBe('previous 12 days');
  expect(label({ kind: 'custom', from: '2026-12-01', to: '2026-12-31' })).toBe('previous 25 days');
  expect(label({ kind: 'calendar', key: 'this_week' })).toBe('previous week');
  expect(label({ kind: 'calendar', key: 'last_month' })).toBe('previous month');
  expect(label({ kind: 'calendar', key: 'this_year' })).toBe('previous year');
  expect(label({ kind: 'rolling', key: 'all' })).toBeUndefined();
});

describe('ridgeSpan', () => {
  const history = { from: '2026-12-10', to: '2026-12-25' };
  const span = (sel: RangeSel, bounds?: Span) => ridgeSpan(sel, 'UTC', XMAS, bounds);

  it('is what the range names, inside the history for a rolling one', () => {
    const november = { from: '2026-11-01', to: '2026-11-30' };
    expect(span({ kind: 'custom', ...november }, history)).toEqual(november);
    expect(span({ kind: 'rolling', key: '30d' })).toEqual({ from: '2026-11-26', to: '2026-12-25' });
    expect(span({ kind: 'rolling', key: '30d' }, history)).toEqual(history);
  });

  it('is unknown for all time without a history', () => {
    expect(span({ kind: 'rolling', key: 'all' })).toBeNull();
    expect(span({ kind: 'rolling', key: 'all' }, history)).toEqual(history);
  });

  it('ends today when the range ends in the future', () => {
    expect(span({ kind: 'custom', from: '2026-12-01', to: '2026-12-31' }))
      .toEqual({ from: '2026-12-01', to: '2026-12-25' });
    expect(span({ kind: 'rolling', key: 'all' }, { from: '2026-12-01', to: '2027-01-31' }))
      .toEqual({ from: '2026-12-01', to: '2026-12-25' });
    const january = { from: '2027-01-01', to: '2027-01-31' };
    expect(span({ kind: 'custom', ...january })).toEqual(january);
  });
});

describe('ridgeSource', () => {
  const src = (sel: RangeSel, now = XMAS) => ridgeSource(ridgeSpan(sel, 'UTC', now), 'day');

  it('draws one- and two-day ranges from the clock', () => {
    expect(src({ kind: 'rolling', key: '24h' })).toBe('clock');
    expect(src({ kind: 'custom', from: '2026-12-01', to: '2026-12-01' })).toBe('clock');
    expect(src({ kind: 'calendar', key: 'this_week' }, at('2026-12-21T12:00:00Z'))).toBe('clock');
    expect(src({ kind: 'custom', from: '2026-12-01', to: '2026-12-03' })).toBe('buckets');
    expect(src({ kind: 'rolling', key: '7d' })).toBe('buckets');
  });

  it('draws anything with fewer than three buckets from the clock', () => {
    const tenDays = { from: '2026-12-16', to: '2026-12-25' };
    expect(ridgeSource(tenDays, 'day')).toBe('buckets');
    expect(ridgeSource(tenDays, 'week')).toBe('clock');
    expect(ridgeSource({ from: '2026-12-13', to: '2026-12-21' }, 'week')).toBe('buckets');
    expect(ridgeSource({ from: '2026-11-30', to: '2026-12-25' }, 'month')).toBe('clock');
    expect(ridgeSource({ from: '2026-10-31', to: '2026-12-01' }, 'month')).toBe('buckets');
  });

  it('draws from the clock when no days are known', () => {
    expect(ridgeSource(null, 'month')).toBe('clock');
  });

  it('measures a rolling range inside the history', () => {
    const history = { from: '2026-12-24', to: '2026-12-25' };
    const young = (sel: RangeSel) => ridgeSource(ridgeSpan(sel, 'UTC', XMAS, history), 'day');
    expect(young({ kind: 'rolling', key: 'all' })).toBe('clock');
    expect(young({ kind: 'rolling', key: '30d' })).toBe('clock');
    expect(young({ kind: 'custom', from: '2026-12-01', to: '2026-12-03' })).toBe('buckets');
  });
});

describe('fillBuckets', () => {
  const point = (day: string, n: number): MetricPoint =>
    ({ period: `${day}T00:00:00`, listens: n, artists: n + 1, albums: n + 2, seconds: n * 100 });
  const zero = (day: string): MetricPoint =>
    ({ period: `${day}T00:00:00`, listens: 0, artists: 0, albums: 0, seconds: 0 });

  it('fills missing days at the start, in the middle and at the end', () => {
    const points = [point('2026-12-02', 3), point('2026-12-04', 5)];
    expect(fillBuckets(points, 'day', { from: '2026-12-01', to: '2026-12-05' })).toEqual([
      zero('2026-12-01'), point('2026-12-02', 3), zero('2026-12-03'),
      point('2026-12-04', 5), zero('2026-12-05')
    ]);
  });

  it('starts weeks on the Monday of the first day', () => {
    const points = [point('2026-11-30', 2), point('2026-12-14', 4)];
    expect(fillBuckets(points, 'week', { from: '2026-12-02', to: '2026-12-20' })).toEqual([
      point('2026-11-30', 2), zero('2026-12-07'), point('2026-12-14', 4)
    ]);
  });

  it('walks months across a year', () => {
    const points = [point('2026-01-01', 7)];
    expect(fillBuckets(points, 'month', { from: '2025-11-15', to: '2026-02-01' })).toEqual([
      zero('2025-11-01'), zero('2025-12-01'), point('2026-01-01', 7), zero('2026-02-01')
    ]);
  });

  it('drops points outside the span', () => {
    const points = [point('2026-11-30', 1), point('2026-12-01', 2), point('2026-12-02', 3)];
    expect(fillBuckets(points, 'day', { from: '2026-12-01', to: '2026-12-01' }))
      .toEqual([point('2026-12-01', 2)]);
  });

  it('gives zero buckets without any points', () => {
    expect(fillBuckets([], 'day', { from: '2026-12-01', to: '2026-12-02' }))
      .toEqual([zero('2026-12-01'), zero('2026-12-02')]);
  });
});
