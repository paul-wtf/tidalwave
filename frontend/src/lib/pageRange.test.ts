import { describe, expect, it } from 'vitest';
import type { Bucket, MetricPoint } from '#lib/api/client.ts';
import {
  askedSpan, limitsOf, listensRidge, ridgeBuckets, ridgeDays, sharedSel, type Asked
} from './pageRange';
import type { HistoryState } from './stores/history';
import type { RangeSel } from './stores/range';

const TODAY = '2026-12-25';
const ALL: RangeSel = { kind: 'rolling', key: 'all' };
const LOADING: HistoryState = { state: 'loading' };
const NOTHING_LATE = { scope: null, history: LOADING };

const historyOf = (from: string, to = TODAY): HistoryState =>
  ({ state: 'ready', span: { from, to }, counts: [] });

function ask(sel: RangeSel, more: Partial<Asked> = {}, bucket: Bucket = 'day'): Asked {
  return {
    query: { params: {}, bucket, compare: false },
    sel, tz: 'UTC', now: new Date(`${TODAY}T12:00:00Z`), scope: null, ...more
  };
}

const point = (day: string, listens: number): MetricPoint =>
  ({ period: `${day}T00:00:00`, listens, artists: 1, albums: 1, seconds: 60 });
const days = (points: MetricPoint[] | null) => points?.map((p) => p.period.slice(0, 10));

describe('sharedSel', () => {
  it('is the narrowed range, or all of the scope', () => {
    expect(sharedSel({ from: '2026-09-08', to: '2026-09-17' }))
      .toEqual({ kind: 'custom', from: '2026-09-08', to: '2026-09-17' });
    expect(sharedSel(null)).toEqual(ALL);
  });
});

describe('limitsOf', () => {
  const berlin = { span: { from: '2026-09-01', to: '2026-09-30' }, tz: 'Europe/Berlin' };
  const auckland = { span: { from: '2026-10-01', to: '2026-10-31' }, tz: 'Pacific/Auckland' };

  it('takes days and timezone of a share from the scope that arrives late', () => {
    expect(limitsOf(ask(ALL, { token: 'tok' }), { scope: berlin, history: LOADING }))
      .toEqual({ bounds: berlin.span, tz: 'Europe/Berlin' });
  });

  it('keeps days and timezone of the scope that was known when it asked', () => {
    const asked = ask(ALL, { token: 'tok', scope: berlin, tz: 'Europe/Berlin' });
    expect(limitsOf(asked, { scope: auckland, history: LOADING }))
      .toEqual({ bounds: berlin.span, tz: 'Europe/Berlin' });
  });

  it('has no bounds for a share without a scope, whatever the history says', () => {
    expect(limitsOf(ask(ALL, { token: 'tok' }), { scope: null, history: historyOf('2024-06-10') }))
      .toEqual({ tz: 'UTC' });
  });

  it.each<HistoryState>([LOADING, { state: 'empty' }, { state: 'unavailable' }])(
    'has no bounds in the own view while the history is $state',
    (history) => {
      expect(limitsOf(ask(ALL, { tz: 'Europe/Berlin' }), { scope: null, history }))
        .toEqual({ tz: 'Europe/Berlin' });
    }
  );

  it('ends the own history on the day of the request in the timezone of the request', () => {
    const asked = ask(ALL, { tz: 'Europe/Berlin', now: new Date('2026-12-25T23:30:00Z') });
    expect(limitsOf(asked, { scope: auckland, history: historyOf('2024-06-10') }))
      .toEqual({ bounds: { from: '2024-06-10', to: '2026-12-26' }, tz: 'Europe/Berlin' });
  });
});

describe('askedSpan', () => {
  const bounds = { from: '2026-12-10', to: TODAY };

  it('is unknown without bounds', () => {
    expect(askedSpan(ask({ kind: 'rolling', key: '30d' }), { tz: 'UTC' })).toBeNull();
  });

  it('is all of the bounds over all time, and cut to them for a rolling range', () => {
    expect(askedSpan(ask(ALL), { bounds, tz: 'UTC' })).toEqual(bounds);
    expect(askedSpan(ask({ kind: 'rolling', key: '30d' }), { bounds, tz: 'UTC' })).toEqual(bounds);
  });

  it('counts the days in the timezone of the limits', () => {
    const asked = ask({ kind: 'rolling', key: '7d' });
    const limits = { bounds: { from: '2026-01-01', to: '2026-12-26' }, tz: 'Pacific/Auckland' };
    expect(askedSpan(asked, limits)).toEqual({ from: '2026-12-20', to: '2026-12-26' });
  });

  it('keeps the days to come, which the ridge leaves out', () => {
    const asked = ask({ kind: 'custom', from: '2026-12-01', to: '2026-12-31' });
    expect(askedSpan(asked, { bounds, tz: 'UTC' })).toEqual({ from: '2026-12-01', to: '2026-12-31' });
    expect(ridgeDays(asked, { bounds, tz: 'UTC' })).toEqual({ from: '2026-12-01', to: TODAY });
  });
});

describe('ridgeDays', () => {
  it('needs bounds only for all time', () => {
    expect(ridgeDays(ask({ kind: 'rolling', key: '7d' }), { tz: 'UTC' }))
      .toEqual({ from: '2026-12-19', to: TODAY });
    expect(ridgeDays(ask(ALL), { tz: 'UTC' })).toBeNull();
  });
});

describe('ridgeBuckets', () => {
  const buckets = (points: MetricPoint[], asked: Asked, late: Parameters<typeof limitsOf>[1] = NOTHING_LATE) =>
    ridgeBuckets(points, asked, limitsOf(asked, late));

  it('fills the days without listens', () => {
    const filled = buckets(
      [point('2026-12-02', 5)], ask({ kind: 'custom', from: '2026-12-01', to: '2026-12-03' })
    );
    expect(days(filled)).toEqual(['2026-12-01', '2026-12-02', '2026-12-03']);
    expect(filled?.map((p) => p.listens)).toEqual([0, 5, 0]);
  });

  it('leaves fewer than three buckets to the clock', () => {
    const two = ask({ kind: 'custom', from: '2026-12-01', to: '2026-12-02' });
    expect(buckets([point('2026-12-01', 5), point('2026-12-02', 5)], two)).toBeNull();
    const twoWeeks = ask({ kind: 'custom', from: '2026-12-14', to: '2026-12-25' }, {}, 'week');
    expect(buckets([point('2026-12-14', 5)], twoWeeks)).toBeNull();
  });

  it('reaches from the first to the last listen while the span is unknown', () => {
    const points = [point('2026-09-01', 5), point('2026-12-01', 2)];
    expect(days(buckets(points, ask(ALL, {}, 'month'))))
      .toEqual(['2026-09-01', '2026-10-01', '2026-11-01', '2026-12-01']);
    expect(buckets([], ask(ALL, {}, 'month'))).toBeNull();
  });

  it('reaches back to the start of a history that arrives late', () => {
    const late = { scope: null, history: historyOf('2026-08-10') };
    expect(days(buckets([point('2026-12-01', 2)], ask(ALL, {}, 'month'), late)))
      .toEqual(['2026-08-01', '2026-09-01', '2026-10-01', '2026-11-01', '2026-12-01']);
  });

  it('ends today in the timezone of a scope that arrives late', () => {
    const asked = ask(ALL, { token: 'tok' });
    const scope = { span: { from: '2026-12-24', to: '2026-12-26' }, tz: 'Pacific/Auckland' };
    expect(days(buckets([point('2026-12-24', 4)], asked, { scope, history: LOADING })))
      .toEqual(['2026-12-24', '2026-12-25', '2026-12-26']);
  });
});

describe('listensRidge', () => {
  const HOURS = Array.from({ length: 24 }, (_, h) => (h === 20 ? 30 : 1));
  const threeDays = ask({ kind: 'custom', from: '2026-12-01', to: '2026-12-03' });
  const oneDay = ask({ kind: 'custom', from: '2026-12-01', to: '2026-12-01' });
  const ridge = (points: MetricPoint[], hours: number[] | null, asked: Asked) =>
    listensRidge(points, hours, asked, { tz: 'UTC' });

  it('has the listens of each bucket, also of a silent one', () => {
    const { series, tip } = ridge([point('2026-12-01', 5), point('2026-12-03', 2)], HOURS, threeDays);
    expect(series).toEqual([5, 0, 2]);
    expect(tip?.(1)).toEqual({ label: '2 Dec 2026', value: '0 songs' });
  });

  it('names the bucket by its unit', () => {
    const { tip } = ridge(
      [point('2026-09-01', 5)], null, ask({ kind: 'custom', from: '2026-09-01', to: '2026-11-30' }, {}, 'month')
    );
    expect(tip?.(0)).toEqual({ label: 'Sept 2026', value: '5 songs' });
  });

  it('has the hours of a range that is too short for buckets', () => {
    const { series, tip } = ridge([point('2026-12-01', 53)], HOURS, oneDay);
    expect(series).toEqual(HOURS);
    expect(tip?.(20)).toEqual({ label: '8 pm', value: '30 songs' });
  });

  it('is empty for such a range without hours', () => {
    expect(ridge([point('2026-12-01', 53)], null, oneDay)).toEqual({ series: [] });
  });

  it('is flat, not empty, without listens', () => {
    expect(ridge([], null, threeDays).series).toEqual([0, 0, 0]);
    const silent = new Array<number>(24).fill(0);
    expect(ridge([], silent, oneDay).series).toEqual(silent);
  });
});
