import { get } from 'svelte/store';
import { ApiError } from '#lib/api/client.ts';
import { auth, loadMe } from '#lib/stores/auth.ts';

export type DetailState = 'ok' | 'notFound' | 'error';

export function loadDetail<T>(
  shared: boolean,
  fetchAll: () => Promise<T>,
  apply: (result: T) => void,
  setState: (state: DetailState) => void
): () => void {
  let stale = false;
  (async () => {
    try {
      const result = await fetchAll();
      if (stale) return;
      apply(result);
      setState('ok');
    } catch (e) {
      if (stale) return;
      if (e instanceof ApiError && e.status === 404) setState('notFound');
      else if (!shared && e instanceof ApiError && e.status === 401) {
        await loadMe().catch(() => {});
        // Signed out, the layout takes over; otherwise the page would keep the old numbers.
        if (!stale && get(auth).user) setState('error');
      } else setState('error');
    }
  })();
  return () => { stale = true; };
}
