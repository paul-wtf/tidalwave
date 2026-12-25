/** Inclusive local days, YYYY-MM-DD. */
export type Span = { from: string; to: string };

export const DAY_MS = 86_400_000;

type Ymd = [number, number, number];

export function parseYmd(day: string): Ymd {
  const [y, m, d] = day.split('-').map(Number);
  return [y, m, d];
}

export function fmtYmd(y: number, m: number, d: number): string {
  return new Date(Date.UTC(y, m - 1, d)).toISOString().slice(0, 10);
}

export function addDays(day: string, n: number): string {
  const [y, m, d] = parseYmd(day);
  return fmtYmd(y, m, d + n);
}

export function diffDays(a: string, b: string): number {
  const [ay, am, ad] = parseYmd(a);
  const [by, bm, bd] = parseYmd(b);
  return Math.round((Date.UTC(by, bm - 1, bd) - Date.UTC(ay, am - 1, ad)) / DAY_MS);
}

export function spanDays(span: Span): number {
  return diffDays(span.from, span.to) + 1;
}

export function lastDays(days: number, to: string): Span {
  return { from: addDays(to, 1 - days), to };
}

export function localDate(now: Date, tz: string): string {
  return new Intl.DateTimeFormat('en-CA', {
    timeZone: tz, year: 'numeric', month: '2-digit', day: '2-digit'
  }).format(now);
}

export function clampSpan(span: Span, bounds: Span): Span {
  const clamp = (day: string) =>
    day < bounds.from ? bounds.from : day > bounds.to ? bounds.to : day;
  return { from: clamp(span.from), to: clamp(span.to) };
}

export function overlap(span: Span, bounds: Span): Span | null {
  return span.from <= bounds.to && span.to >= bounds.from ? clampSpan(span, bounds) : null;
}
