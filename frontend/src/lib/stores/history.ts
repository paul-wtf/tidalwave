import { get, writable, type Readable } from 'svelte/store';
import { statsApi, type HistoryPoint } from '#lib/api/client.ts';
import { addDays, diffDays, type Span } from '#lib/days.ts';

export type HistoryState =
  | { state: 'loading' }
  | { state: 'empty' }
  | { state: 'unavailable' }
  | { state: 'ready'; span: Span; counts: number[] };

type Bounds = { first?: string; last: string };

export function historyFrom(points: HistoryPoint[], bounds: Bounds): HistoryState {
  const byDay = new Map(points.map((p) => [p.period.slice(0, 10), p.count]));
  const from = bounds.first ?? points[0]?.period.slice(0, 10);
  if (!points.length) return { state: 'empty' };
  const counts = Array.from(
    { length: diffDays(from, bounds.last) + 1 },
    (_, i) => byDay.get(addDays(from, i)) ?? 0
  );
  if (!counts.some(Boolean)) return { state: 'empty' };
  return { state: 'ready', span: { from, to: bounds.last }, counts };
}

const store = writable<HistoryState>({ state: 'loading' });
export const history: Readable<HistoryState> = { subscribe: store.subscribe };

let calls = 0;
let loadedToken: string | undefined;

/** For a change of the view: drops the series and any load that is still on its way. */
export function clearHistory(): void {
  calls++;
  store.set({ state: 'loading' });
}

function settle(token: string | undefined, next: HistoryState): void {
  const reload = token === loadedToken && get(store).state === 'ready';
  if (next.state === 'unavailable' && reload) return;
  loadedToken = token;
  store.set(next);
}

/** For a view whose bounds cannot be had: a series it already shows stays. */
export function failHistory(token: string | undefined): void {
  calls++;
  settle(token, { state: 'unavailable' });
}

export async function loadHistory(token: string | undefined, bounds: Bounds): Promise<void> {
  const call = ++calls;
  // A reload keeps the old state: going through "loading" would flip the bucket of all time.
  if (token !== loadedToken) store.set({ state: 'loading' });
  let next: HistoryState;
  try {
    next = historyFrom(await statsApi(token).history('day'), bounds);
  } catch {
    next = { state: 'unavailable' };
  }
  if (call === calls) settle(token, next);
}
