import type { Bucket } from '#lib/api/client.ts';
import type { PageQuery } from '#lib/stores/sharedRange.ts';

/** The bucket picked on a trend chart, which holds only for the query it was picked under. */
export function bucketChoice(query: () => PageQuery) {
  // Raw, because a proxied copy of the query would never compare equal to it.
  let picked = $state.raw<{ query: PageQuery; bucket: Bucket } | null>(null);
  const current = $derived(picked?.query === query() ? picked.bucket : query().bucket);
  return {
    get current() {
      return current;
    },
    pick(bucket: Bucket) {
      picked = { query: query(), bucket };
    }
  };
}
