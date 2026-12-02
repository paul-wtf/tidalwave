import { derived, writable } from 'svelte/store';
import type { StatsParams } from '#lib/api/client.ts';

export interface SharedRange {
  from: string;
  to: string;
}

/** Optional narrower date window chosen inside a shared /s/[token] view. */
export const sharedRange = writable<SharedRange | null>(null);

export const sharedRangeParams = derived(sharedRange, ($r): StatsParams | undefined => {
  if (!$r) return undefined;
  const endDate = new Date(`${$r.to}T00:00:00Z`);
  endDate.setUTCDate(endDate.getUTCDate() + 1);
  return { start: $r.from, end: endDate.toISOString().slice(0, 10) };
});
