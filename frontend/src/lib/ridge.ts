export type RidgeBox = { width: number; floor: number; swing: number };
export type Point = [number, number];

export const HERO = {
  height: 452,
  front: { floor: 424, swing: 252 },
  near: { floor: 398, swing: 190 },
  far: { floor: 362, swing: 140 }
};
export const HERO_PHONE = {
  height: 180,
  front: { floor: 168, swing: 110 },
  near: { floor: 156, swing: 80 }
};
/** The floor lies `lift` above the bottom of the page head. */
export const SMALL = { swing: 84, lift: 16 };

const round = (n: number) => Math.round(n * 10) / 10;

export function ridgePoints(values: number[], max: number, box: RidgeBox): Point[] {
  const step = values.length > 1 ? box.width / (values.length - 1) : 0;
  return values.map((value, i) => [
    round(i * step),
    round(box.floor - (max > 0 ? (value / max) * box.swing : 0))
  ]);
}

export function ridgeLine(points: Point[]): string {
  return points.length ? `M${points.map((p) => p.join(',')).join('L')}` : '';
}

export function ridgeArea(points: Point[], bottom: number): string {
  if (!points.length) return '';
  return `${ridgeLine(points)}L${points[points.length - 1][0]},${bottom}L${points[0][0]},${bottom}Z`;
}

export function peakIndex(values: number[]): number | null {
  const max = Math.max(0, ...values);
  return max > 0 ? values.indexOf(max) : null;
}

export function nearestIndex(x: number, width: number, count: number): number {
  if (width <= 0) return 0;
  const i = Math.round((x / width) * (count - 1));
  return Math.max(0, Math.min(count - 1, i));
}
