import { get } from 'svelte/store';
import { statsApi } from '#lib/api/client.ts';
import { localDate } from '#lib/days.ts';
import { auth } from './auth';
import { history, loadHistory } from './history';
import { now } from './now';
import { scopeBounds, sharedScope } from './sharedRange';

let calls = 0;

async function boundsOf(token: string): Promise<ReturnType<typeof scopeBounds>> {
  try {
    return scopeBounds(await statsApi(token).scope(), get(now));
  } catch {
    return { last: localDate(get(now), 'UTC'), tz: 'UTC' };
  }
}

/** Loads the history up to today: the user's own, or that of a share together with its scope. */
export async function loadViewHistory(token?: string): Promise<void> {
  const call = ++calls;
  if (token == null) {
    await loadHistory(undefined, { last: localDate(get(now), get(auth).user?.timezone ?? 'UTC') });
    return;
  }
  const bounds = await boundsOf(token);
  if (call !== calls) return;
  await loadHistory(token, bounds);
  if (call !== calls) return;
  const { first, last, tz } = bounds;
  const loaded = get(history);
  if (loaded.state === 'ready') sharedScope.set({ span: loaded.span, tz });
  else if (first) sharedScope.set({ span: { from: first, to: last }, tz });
}
