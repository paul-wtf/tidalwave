const MIN_HEIGHT = 16;

/** For text at 11px: JetBrains Mono has Latin, Greek and Cyrillic, the rest comes from wider fonts. */
export function estimateWidth(text: string): number {
  return [...text].reduce((sum, char) => sum + (/[\u0000-\u052f\u1e00-\u1fff]/.test(char) ? 6.6 : 11), 0);
}

/** Measures text in a CSS font, or estimates where there is no canvas. */
export function textMeasure(font: string): (text: string) => number {
  const context = document.createElement('canvas').getContext('2d');
  if (!context) return estimateWidth;
  context.font = font;
  return (text) => context.measureText(text).width;
}

/** Where a name of `textWidth` fits into an area, or null. Everything in pixels, y down. */
export function areaName(
  tops: number[], bottoms: number[], width: number, textWidth: number
): { x: number; y: number } | null {
  if (textWidth > width) return null;
  const step = width / (tops.length - 1);
  const heights = tops.map((top, i) => bottoms[i] - top);
  const tallest = heights.indexOf(Math.max(...heights));
  const x = Math.min(Math.max(tallest * step, textWidth / 2), width - textWidth / 2);
  const [from, to] = [x - textWidth / 2, x + textWidth / 2];

  const at = (edge: number[], px: number) => {
    const i = Math.min(Math.floor(px / step), edge.length - 2);
    return edge[i] + (edge[i + 1] - edge[i]) * (px / step - i);
  };
  const under = (edge: number[]) => [
    at(edge, from), ...edge.filter((_, i) => i * step > from && i * step < to), at(edge, to)
  ];
  const top = Math.max(...under(tops));
  const bottom = Math.min(...under(bottoms));
  return bottom - top >= MIN_HEIGHT ? { x, y: (top + bottom) / 2 } : null;
}
