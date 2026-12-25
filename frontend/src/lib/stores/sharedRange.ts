import { derived, writable } from 'svelte/store';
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

/** Optional narrower date window chosen inside a shared /s/[token] view. */
export const sharedRange = writable<SharedRange | null>(null);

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

export const sharedRangeParams = derived(sharedRange, narrowedParams);

export const sharedQuery = onChange(
  derived([sharedRange, sharedScope], ([$range, $scope]) => {
    const span = $range ?? $scope?.span;
    const params = narrowedParams($range);
    const bucket = span ? bucketForDays(spanDays(span)) : 'day';
    const value: PageQuery = { params, bucket, compare: false };
    return { key: [params, bucket], value };
  })
);
