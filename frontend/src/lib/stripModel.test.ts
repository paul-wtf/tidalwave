import { describe, expect, it } from 'vitest';
import type { HistoryState } from '#lib/stores/history.ts';
import type { RangeSel } from '#lib/stores/range.ts';
import { narrowed, ownPreset, ownStrip, sharedPreset, sharedStrip } from './stripModel';

const NOW = new Date('2026-12-25T12:00:00Z');
const TODAY = '2026-12-25';
const HISTORY: HistoryState = {
  state: 'ready', span: { from: '2021-05-27', to: TODAY }, counts: new Array(2039).fill(1)
};
const LOADING: HistoryState = { state: 'loading' };
const ALL: RangeSel = { kind: 'rolling', key: 'all' };
const MONTH: RangeSel = { kind: 'rolling', key: '30d' };
const JANUARY_2019: RangeSel = { kind: 'custom', from: '2019-01-01', to: '2019-01-31' };
const MARCH: RangeSel = { kind: 'custom', from: '2026-03-01', to: '2026-03-31' };

const own = (sel: RangeSel, history: HistoryState = HISTORY) => ownStrip(sel, 'UTC', NOW, history);

describe('ownStrip', () => {
  it('shows a rolling range with its preset', () => {
    expect(own(MONTH)).toEqual({
      span: { from: '2026-11-26', to: TODAY },
      presets: ['7d', '30d', '90d', '365d', 'all'],
      active: '30d',
      lines: ['Nov 26 – Dec 25', 'Last 30 days']
    });
  });

  it('keeps the dates of a range outside the history', () => {
    const strip = own(JANUARY_2019);
    expect(strip.span).toEqual({ from: '2019-01-01', to: '2019-01-31' });
    expect(strip.lines).toEqual(['Jan 1, 2019 – Jan 31, 2019', '31 days selected']);
  });

  it('says since when all time counts', () => {
    expect(own(ALL).lines).toEqual(['All time', 'since May 27, 2021']);
    expect(own(ALL).span).toEqual({ from: '2021-05-27', to: TODAY });
  });

  it('has lines but no window while the history is not there', () => {
    expect(own(MONTH, LOADING)).toMatchObject({
      span: null, active: '30d', lines: ['Nov 26 – Dec 25', 'Last 30 days']
    });
    expect(own(ALL, LOADING)).toMatchObject({ span: null, lines: ['All time', ''] });
  });

  it('names the days of the requests when the history still ends yesterday', () => {
    const old: HistoryState = {
      state: 'ready', span: { from: '2021-05-27', to: '2026-12-24' }, counts: new Array(2038).fill(1)
    };
    expect(own(MONTH, old).lines[0]).toBe('Nov 26 – Dec 25');
    expect(own(MONTH, old).span).toEqual({ from: '2026-11-26', to: TODAY });
    expect(ownPreset('7d', MONTH, 'UTC', NOW, old)).toEqual({ kind: 'rolling', key: '7d' });
  });
});

describe('ownPreset', () => {
  const press = (key: '90d' | 'all', sel: RangeSel, history: HistoryState = HISTORY) =>
    ownPreset(key, sel, 'UTC', NOW, history);

  it('is rolling when the selection ends today', () => {
    expect(press('90d', MONTH)).toEqual({ kind: 'rolling', key: '90d' });
  });

  it('keeps the end of a selection in the past', () => {
    const until = { kind: 'custom', from: '2026-01-01', to: '2026-03-31' };
    expect(press('90d', MARCH)).toEqual(until);
    expect(press('90d', MARCH, LOADING)).toEqual(until);
  });

  it('starts from today when the selection shares no day with the history', () => {
    expect(press('90d', JANUARY_2019)).toEqual({ kind: 'rolling', key: '90d' });
  });

  it('goes back to all time from anywhere', () => {
    expect(press('all', MARCH)).toEqual(ALL);
    expect(press('90d', ALL, LOADING)).toEqual({ kind: 'rolling', key: '90d' });
  });
});

describe('sharedStrip', () => {
  const SCOPE = { from: '2026-11-01', to: '2026-11-20' };
  const WEEK = { from: '2026-11-14', to: '2026-11-20' };
  const history: HistoryState = { state: 'ready', span: SCOPE, counts: new Array(20).fill(1) };

  it('selects the whole scope until it is narrowed', () => {
    expect(sharedStrip(null, SCOPE, TODAY, history)).toEqual({
      span: SCOPE, presets: ['7d', 'all'], active: 'all',
      lines: ['Nov 1 – Nov 20', 'Whole shared range']
    });
  });

  it('counts the days of a narrowed range', () => {
    expect(sharedStrip(WEEK, SCOPE, TODAY, history)).toMatchObject({
      span: WEEK, active: null, lines: ['Nov 14 – Nov 20', '7 days selected']
    });
  });

  it('treats dates that cover the scope as the whole range', () => {
    expect(sharedStrip({ ...SCOPE }, SCOPE, TODAY, history)).toMatchObject({
      active: 'all', lines: ['Nov 1 – Nov 20', 'Whole shared range']
    });
  });

  it('offers only all while the scope is unknown', () => {
    expect(sharedStrip(null, null, TODAY, LOADING)).toEqual({
      span: null, presets: ['all'], active: 'all', lines: ['Whole shared range', '']
    });
  });

  it('keeps the dates of a known scope without a history', () => {
    expect(sharedStrip(null, SCOPE, TODAY, { state: 'unavailable' })).toMatchObject({
      span: null, presets: ['7d', 'all'], lines: ['Nov 1 – Nov 20', 'Whole shared range']
    });
  });

  it('a preset narrows from the end of the selection, and all clears it', () => {
    expect(sharedPreset('7d', null, SCOPE)).toEqual(WEEK);
    expect(sharedPreset('7d', { from: '2026-11-02', to: '2026-11-10' }, SCOPE))
      .toEqual({ from: '2026-11-04', to: '2026-11-10' });
    expect(sharedPreset('all', WEEK, SCOPE)).toBeNull();
  });

  it('a preset starts from the whole scope when the selection shares no day with it', () => {
    expect(sharedPreset('7d', { from: '2025-01-01', to: '2025-12-31' }, SCOPE)).toEqual(WEEK);
  });

  it('is not narrowed by a span as long as the scope', () => {
    expect(narrowed({ ...SCOPE }, SCOPE)).toBeNull();
    expect(narrowed(WEEK, SCOPE)).toEqual(WEEK);
  });
});
