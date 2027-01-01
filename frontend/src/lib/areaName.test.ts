import { describe, it, expect } from 'vitest';
import { areaName, estimateWidth } from './areaName.ts';

describe('estimateWidth', () => {
  it.each([
    ['post-rock 90s', 13 * 6.6],
    ['Éntekhno', 8 * 6.6],
    ['λαϊκό', 5 * 6.6],
    ['русский рок', 11 * 6.6],
    ['日本の伝統音楽', 7 * 11],
    ['J-pop 日本', 6 * 6.6 + 2 * 11],
    ['국악', 2 * 11],
    ['🎸', 11]
  ])('of %s', (text, width) => {
    expect(estimateWidth(text)).toBeCloseTo(width);
  });
});

describe('areaName', () => {
  it('puts the name at the tallest period', () => {
    expect(areaName([80, 40, 80], [100, 100, 100], 200, 20)).toEqual({ x: 100, y: 72 });
  });
  it('keeps the name inside the chart at the first and last period', () => {
    expect(areaName([0, 0], [60, 60], 200, 50)).toEqual({ x: 25, y: 30 });
    expect(areaName([40, 0], [60, 60], 200, 50)).toEqual({ x: 175, y: 35 });
  });
  it('leaves the name out of a thin area', () => {
    expect(areaName([85, 85], [100, 100], 200, 20)).toBeNull();
  });
  it('leaves the name out where a slope would cut it', () => {
    expect(areaName([100, 60, 100], [100, 100, 100], 200, 180)).toBeNull();
  });
  it('leaves the name out where a period under the text is thin', () => {
    expect(areaName([40, 90, 40, 40], [100, 100, 100, 100], 300, 250)).toBeNull();
  });
  it('leaves a name that is wider than the chart out', () => {
    expect(areaName([0, 0], [60, 60], 40, 50)).toBeNull();
  });
});
