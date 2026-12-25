import { derived, writable, type Writable } from 'svelte/store';
import type { Bucket, ScopeInfo, StatsParams } from '#lib/api/client.ts';
import { addDays, localDate, spanDays, type Span } from '#lib/days.ts';
import { onChange } from './onChange';
import { bucketForDays } from './range';

export interface SharedRange {
  from: string;
  to: string;
}

export type SharedScope = { span: Span; tz: string };
export type PageQuery = { params: StatsParams | undefined; bucket: Bucket; compare: boolean };

const picked = writable<{ range: SharedRange | null }>({ range: null });

/**
 * Optional narrower date window chosen inside a shared /s/[token] view. Unlike a plain store it also
 * notifies for null over null: "all" picked again is still a pick.
 */
export const sharedRange: Pick<Writable<SharedRange | null>, 'subscribe' | 'set'> = {
  // `derived` needs the invalidator passed on.
  subscribe: (run, invalidate) => picked.subscribe(({ range }) => run(range), invalidate && (() => invalidate())),
  set: (range) => picked.set({ range })
};

export const sharedScope = writable<SharedScope | null>(null);

export function scopeBounds(info: ScopeInfo, now: Date): { first?: string; last: string; tz: string } {
  const day = (instant: number) => localDate(new Date(instant), info.tz);
  return {
    first: info.floor ? day(Date.parse(info.floor)) : undefined,
    // The ceiling is exclusive.
    last: day(info.ceiling ? Date.parse(info.ceiling) - 1 : now.getTime()),
    tz: info.tz
  };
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
