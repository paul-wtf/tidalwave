import { describe, expect, it } from 'vitest';
import { nearestIndex, peakIndex, ridgeArea, ridgeLine, ridgePoints } from './ridge';

describe('ridge', () => {
  const box = { width: 100, floor: 424, swing: 252 };

  it('spreads buckets over the width and scales them to the swing', () => {
    expect(ridgePoints([0, 5, 10], 10, box)).toEqual([[0, 424], [50, 298], [100, 172]]);
  });

  it('stays on the floor without listens', () => {
    expect(ridgePoints([0, 0, 0], 0, box)).toEqual([[0, 424], [50, 424], [100, 424]]);
  });

  it('rounds coordinates to one decimal', () => {
    expect(ridgePoints([1, 1, 1, 1], 3, box)).toEqual(
      [[0, 340], [33.3, 340], [66.7, 340], [100, 340]]
    );
  });

  it('puts a single bucket at the start', () => {
    expect(ridgePoints([5], 10, box)).toEqual([[0, 298]]);
  });

  it('builds the line and the closed area', () => {
    const p = ridgePoints([0, 5, 10], 10, box);
    expect(ridgeLine(p)).toBe('M0,424L50,298L100,172');
    expect(ridgeArea(p, 452)).toBe('M0,424L50,298L100,172L100,452L0,452Z');
  });

  it('draws nothing without points', () => {
    expect(ridgeLine([])).toBe('');
    expect(ridgeArea([], 452)).toBe('');
  });

  it('finds the first peak, or none', () => {
    expect(peakIndex([1, 9, 9, 2])).toBe(1);
    expect(peakIndex([0, 0])).toBeNull();
    expect(peakIndex([])).toBeNull();
  });

  it('maps a pointer position to the nearest bucket', () => {
    expect(nearestIndex(0, 100, 3)).toBe(0);
    expect(nearestIndex(74, 100, 3)).toBe(1);
    expect(nearestIndex(76, 100, 3)).toBe(2);
    expect(nearestIndex(500, 100, 3)).toBe(2);
    expect(nearestIndex(-5, 100, 3)).toBe(0);
    expect(nearestIndex(10, 0, 3)).toBe(0);
  });
});
