import { describe, expect, it } from 'vitest';
import { dialPoint, dialSector } from './dial';

const close = (point: [number, number], x: number, y: number) => {
  expect(point[0]).toBeCloseTo(x);
  expect(point[1]).toBeCloseTo(y);
};

describe('dialPoint', () => {
  it('puts midnight at the top and runs clockwise', () => {
    close(dialPoint(0, 10), 0, -10);
    close(dialPoint(6, 10), 10, 0);
    close(dialPoint(12, 10), 0, 10);
    close(dialPoint(18, 10), -10, 0);
  });
});

describe('dialSector', () => {
  it('spans one hour between the inner and outer radius', () => {
    const numbers = dialSector(0, 40, 80, 0).match(/-?\d+\.\d+/g)!.map(Number);
    const [x0, y0, x1, y1] = numbers;
    expect([x0, y0, x1, y1]).toEqual([0, -40, 0, -80]);
    const [endX, endY] = dialPoint(1, 80);
    expect(numbers).toContain(Number(endX.toFixed(2)));
    expect(numbers).toContain(Number(endY.toFixed(2)));
  });

  it('splits an hour into two halves that meet in the middle', () => {
    expect(dialSector(0, 40, 80, 0.12, [0, 0.5])).toContain('L1.26,-79.99 A80,80 0 0 1 10.44,-79.32');
    expect(dialSector(0, 40, 80, 0.12, [0.5, 1])).toContain('L10.44,-79.32 A80,80 0 0 1 19.49,-77.59');
  });

  it('draws a whole hour when no part is given', () => {
    expect(dialSector(3, 40, 80)).toBe(
      'M28.73,-27.84 L57.45,-55.67 A80,80 0 0 1 68.65,-41.08 L34.32,-20.54 A40,40 0 0 0 28.73,-27.84 Z'
    );
  });
});
