import { untrack } from 'svelte';
import { page } from '$app/state';
import { statsApi, type MetricPoint, type StatsApi, type StatsParams } from '#lib/api/client.ts';
import { loadDetail, type DetailState } from '#lib/detailLoader.ts';
import { pageRange } from '#lib/pageRange.svelte.ts';
import { listensRidge, type Asked } from '#lib/pageRange.ts';

type Key = 'artist' | 'album' | 'track' | 'genre';
type Answer = { detail: { listens: number; hours?: number[] } };

/**
 * What the detail pages have in common: the item in the address, loaded for the range of the page.
 * `keys` are the parameters that name the item, its title last.
 */
export function detailPage<K extends Key, T extends Answer>(
  token: () => string | undefined,
  keys: K[],
  load: (client: StatsApi, filter: StatsParams & Record<K, string>) => Promise<T>
) {
  type Loaded = Asked & T & { id: string; points: MetricPoint[] };

  let arrived = $state.raw<Loaded | null>(null);
  let outcome = $state.raw<{ token?: string; title: string; state: DetailState } | null>(null);

  const view = pageRange(token);
  // A string, so that an address that names the same item does not load it again.
  const id = $derived(
    JSON.stringify(Object.fromEntries(keys.map((key) => [key, page.url.searchParams.get(key) ?? ''])))
  );
  /** Old numbers stay while new ones load, but never those of another share. */
  const loaded = $derived(arrived?.token === token() ? arrived : null);
  const loading = $derived(loaded?.query !== view.query || loaded.id !== id);

  $effect(() => {
    const client = statsApi(token());
    const { params, bucket } = view.query;
    const asked = { ...untrack(view.ask), id };
    const item: Record<K, string> = JSON.parse(id);
    const filter = { ...params, ...item };
    return loadDetail(
      asked.token != null,
      () => Promise.all([load(client, filter), client.metricsOverTime(bucket, filter)]),
      ([answer, points]) => (arrived = { ...asked, ...answer, points }),
      (state) => (outcome = { token: asked.token, title: item[keys[keys.length - 1]], state })
    );
  });

  const message = $derived.by(() => {
    if (!outcome || outcome.token !== token() || outcome.state === 'ok') return null;
    return outcome.state === 'notFound'
      ? `Nothing found for ${outcome.title}.`
      : 'Could not load this page. Please try again.';
  });

  const head = $derived({
    span: view.shownSpan(loaded, loading),
    today: view.today,
    tz: view.tz,
    loading,
    ...(loaded && listensRidge(loaded.points, loaded.detail.hours ?? null, loaded, view.limits(loaded)))
  });

  return {
    /** Prefix of the links on the page. */
    get base() { return token() ? `/s/${token()}` : ''; },
    get tz() { return view.tz; },
    get today() { return view.today; },
    get loaded() { return loaded; },
    /** Stands in place of the page when there is nothing to show. */
    get message() { return message; },
    /** What `DetailHead` needs to know about range and ridge. */
    get head() { return head; }
  };
}
