import { derived, get, writable, type Readable, type Writable } from 'svelte/store';
import type { Bucket, ScopeInfo, StatsParams } from '#lib/api/client.ts';
import { addDays, localDate, overlap, spanDays, type Span } from '#lib/days.ts';
import { onChange } from './onChange';
import { bucketForDays } from './range';

export interface SharedRange {
  from: string;
  to: string;
}

export type SharedScope = { span: Span; tz: string };
export type PageQuery = { params: StatsParams | undefined; bucket: Bucket; compare: boolean };

const narrowed = writable<SharedRange | null>(null);
const picks = writable(0);

/** Changes with every pick, also when "all" is picked again and the range stays null. */
export const sharedPicks: Readable<number> = { subscribe: picks.subscribe };

/** Optional narrower date window chosen inside a shared /s/[token] view. Setting it is a pick. */
export const sharedRange: Pick<Writable<SharedRange | null>, 'subscribe' | 'set'> = {
  subscribe: narrowed.subscribe,
  set: (range) => {
    narrowed.set(range);
    picks.update((n) => n + 1);
  }
};

export const sharedScope = writable<SharedScope | null>(null);

/** Takes a scope for the share on screen, and the narrowed range along with it. Not a pick. */
export function moveScope(scope: SharedScope): void {
  const range = get(narrowed);
  const kept = range && overlap(range, scope.span);
  if (kept?.from !== range?.from || kept?.to !== range?.to) narrowed.set(kept);
  sharedScope.set(scope);
}

export function scopeBounds(info: ScopeInfo, now: Date): { first?: string; last: string; tz: string } {
  const day = (instant: number) => localDate(new Date(instant), info.tz);
  const first = info.floor ? day(Date.parse(info.floor)) : undefined;
  // The ceiling is exclusive.
  const last = day(info.ceiling ? Date.parse(info.ceiling) - 1 : now.getTime());
  // The floor comes from the clock of the server, and a share may start in the future.
  return { first, last: first && first > last ? first : last, tz: info.tz };
}

function narrowedParams(r: SharedRange | null): StatsParams | undefined {
  return r ? { start: r.from, end: addDays(r.to, 1) } : undefined;
}

// An open share that moves on to another day while shown gets `{}` for its whole scope, a new one
// each time: pages which read nothing but the params ask again only for a new object.
let whole: StatsParams | undefined;
let shownDay: string | undefined;

export const sharedQuery = onChange(
  derived([sharedRange, sharedScope], ([$range, $scope]) => {
    const span = $range ?? $scope?.span;
    const day = $scope ? `${$scope.span.to} ${$scope.tz}` : undefined;
    if (!day) whole = undefined;
    else if (shownDay && day !== shownDay) whole = {};
    shownDay = day;
    const params = narrowedParams($range) ?? whole;
    const bucket = span ? bucketForDays(spanDays(span)) : 'day';
    const value: PageQuery = { params, bucket, compare: false };
    return { key: [params, bucket, whole && day], value };
  })
);
