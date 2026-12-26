import { fromStore } from 'svelte/store';
import { localDate, type Span } from '#lib/days.ts';
import { askedSpan, limitsOf, sharedSel, type Asked, type Limits } from '#lib/pageRange.ts';
import { auth } from '#lib/stores/auth.ts';
import { history } from '#lib/stores/history.ts';
import { now } from '#lib/stores/now.ts';
import { range, rangeQuery } from '#lib/stores/range.ts';
import { sharedQuery, sharedRange, sharedScope, type PageQuery } from '#lib/stores/sharedRange.ts';
import { selectedSpan } from '#lib/stores/shell.ts';

const stores = {
  auth: fromStore(auth),
  history: fromStore(history),
  now: fromStore(now),
  range: fromStore(range),
  rangeQuery: fromStore(rangeQuery),
  sharedQuery: fromStore(sharedQuery),
  sharedRange: fromStore(sharedRange),
  sharedScope: fromStore(sharedScope),
  selectedSpan: fromStore(selectedSpan)
};

/** The range a page shows: the global one, or with a token that of the share. */
export function pageRange(token: () => string | undefined) {
  const shared = $derived(token() != null);
  const query = $derived<PageQuery>(
    shared ? stores.sharedQuery.current : stores.rangeQuery.current
  );
  const zone = $derived(
    (shared ? stores.sharedScope.current?.tz : stores.auth.current.user?.timezone) ?? 'UTC'
  );
  const today = $derived(localDate(stores.now.current, zone));

  const limits = (asked: Asked): Limits =>
    limitsOf(asked, { scope: stores.sharedScope.current, history: stores.history.current });

  return {
    get query() { return query; },
    get zone() { return zone; },
    /** For formatting: null in a share, whose times come as the wall clock of its owner. */
    get tz() { return shared ? null : zone; },
    get today() { return today; },
    /**
     * `ask` and `limits` read the clock, the selection, the scope and the history: an effect that
     * loads wraps both in `untrack`.
     */
    ask: (): Asked => ({
      token: token(),
      query,
      sel: shared ? sharedSel(stores.sharedRange.current) : stores.range.current,
      tz: zone,
      now: stores.now.current,
      scope: stores.sharedScope.current
    }),
    limits,
    /** The days of the numbers on screen; the strip already shows the new ones while they load. */
    shownSpan: (loaded: Asked | null, loading: boolean): Span | null =>
      loaded && loading
        ? askedSpan(loaded, limits(loaded))
        : (stores.selectedSpan.current?.span ?? null)
  };
}
