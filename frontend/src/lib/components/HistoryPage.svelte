<script lang="ts">
  import type { Readable } from 'svelte/store';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { statsApi, type ListenSource, type RecentItem, type StatsParams } from '#lib/api/client.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { range, rangeQuery } from '#lib/stores/range.ts';
  import { sharedPicks, sharedQuery } from '#lib/stores/sharedRange.ts';
  import { formatCount, formatDuration, formatLongDate, formatTime } from '#lib/format.ts';
  import { albumHref, artistHref, trackHref } from '#lib/links.ts';
  import { groupSessions, matchesSession } from '#lib/sessions.ts';
  import Cover from './Cover.svelte';
  import PageHead from './PageHead.svelte';

  let { token, errorMessage = 'Could not load your listening history. Please try again.' }:
    { token?: string; errorMessage?: string } = $props();

  const PAGE_SIZE = 50;
  const YMD = /^\d{4}-\d{2}-\d{2}$/;
  const SOURCES: { value: '' | ListenSource; label: string }[] = [
    { value: '', label: 'All sources' },
    { value: 'lastfm', label: 'Last.fm' },
    { value: 'scrobble', label: 'Scrobbler' },
    { value: 'spotify', label: 'Spotify' },
    { value: 'listenbrainz', label: 'ListenBrainz' },
    { value: 'apple_music', label: 'Apple Music' },
    { value: 'tidal', label: 'Tidal' }
  ];
  const SOURCE_LABELS: Record<string, string> = {
    spotify: 'Spotify',
    listenbrainz: 'ListenBrainz',
    apple_music: 'Apple Music',
    tidal: 'Tidal'
  };

  const base = $derived(token ? `/s/${token}` : '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));
  const q = $derived(token == null ? $rangeQuery : $sharedQuery);
  // Apart from the bucket, which a list of listens does not have.
  const rangeParams = $derived(q.params);

  const urlDate = $derived.by(() => {
    const raw = page.url.searchParams.get('date') ?? '';
    return YMD.test(raw) ? raw : '';
  });
  const urlSession = $derived(page.url.searchParams.get('session'));
  const urlQuery = $derived(page.url.searchParams.get('q') ?? '');
  const urlSource = $derived.by((): '' | ListenSource => {
    const raw = page.url.searchParams.get('source');
    return raw === 'lastfm' ||
      raw === 'scrobble' ||
      raw === 'spotify' ||
      raw === 'listenbrainz' ||
      raw === 'apple_music' ||
      raw === 'tidal'
      ? raw
      : '';
  });
  const urlArtist = $derived(page.url.searchParams.get('artist') ?? '');
  const urlAlbum = $derived(page.url.searchParams.get('album') ?? '');
  const urlTrack = $derived(page.url.searchParams.get('track') ?? '');

  let dateFilter = $state('');
  let queryInput = $state('');
  let queryFilter = $state('');
  let sourceFilter = $state<'' | ListenSource>('');
  let artistFilter = $state('');
  let albumFilter = $state('');
  let trackFilter = $state('');
  let targetSession = $state<string | null>(null);
  let items = $state<RecentItem[]>([]);
  let hasMore = $state(false);
  let loading = $state(false);
  let loadingMore = $state(false);
  let error = $state(false);
  let debounceTimer: ReturnType<typeof setTimeout> | undefined;

  $effect(() => {
    clearTimeout(debounceTimer);
    dateFilter = urlDate;
    queryInput = urlQuery;
    queryFilter = urlQuery;
    sourceFilter = urlSource;
    artistFilter = urlArtist;
    albumFilter = urlAlbum;
    trackFilter = urlTrack;
    targetSession = urlSession;
  });

  // A range picked after a date replaces it. The pick is watched, not the params, which also move
  // on their own as time passes.
  $effect(() => {
    const picks: Readable<unknown> = token == null ? range : sharedPicks;
    let listening = false;
    const stop = picks.subscribe(() => {
      if (!listening) return;
      dateFilter = '';
      targetSession = null;
    });
    listening = true;
    return stop;
  });

  function nextDay(ymd: string): string {
    const [y, m, d] = ymd.split('-').map(Number);
    return new Date(Date.UTC(y, m - 1, d + 1)).toISOString().slice(0, 10);
  }

  function buildParams(extra: StatsParams = {}): StatsParams {
    const baseRange: StatsParams = dateFilter
      ? { start: dateFilter, end: nextDay(dateFilter) }
      : (rangeParams ?? {});
    return {
      ...baseRange,
      artist: artistFilter || undefined,
      album: albumFilter || undefined,
      track: trackFilter || undefined,
      source: sourceFilter || undefined,
      q: queryFilter.trim() || undefined,
      ...extra
    };
  }

  function onQueryInput(value: string) {
    queryInput = value;
    clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => {
      queryFilter = value;
    }, 250);
  }

  function onSearchSubmit(e: SubmitEvent) {
    e.preventDefault();
    clearTimeout(debounceTimer);
    queryFilter = queryInput;
  }

  // A further page belongs to the list it was asked under.
  let dropMore = () => {};

  $effect(() => {
    const client = statsApi(token);
    const params = buildParams();
    dropMore();
    loading = true;
    error = false;
    hasMore = false;
    loadingMore = false;
    return loadDetail(
      token != null,
      () => client.recent(PAGE_SIZE, params),
      (rows) => {
        items = rows;
        hasMore = rows.length === PAGE_SIZE;
        loading = false;
      },
      (st) => {
        error = st !== 'ok';
        loading = false;
      }
    );
  });

  function loadMore() {
    const last = items.at(-1);
    if (!last || loadingMore) return;
    const client = statsApi(token);
    const params = buildParams({ before_played_at: last.played_at, before_id: last.id });
    loadingMore = true;
    dropMore = loadDetail(
      token != null,
      () => client.recent(PAGE_SIZE, params),
      (rows) => {
        items = [...items, ...rows];
        hasMore = rows.length === PAGE_SIZE;
      },
      (st) => {
        error = st !== 'ok';
        loadingMore = false;
      }
    );
  }

  const sessions = $derived(groupSessions(items));
  const named = $derived(
    [['Artist', artistFilter], ['Album', albumFilter], ['Track', trackFilter]].filter(([, value]) => value)
  );
  const hasFilters = $derived(
    Boolean(dateFilter || queryFilter.trim() || sourceFilter || named.length)
  );

  function clearFilters() {
    clearTimeout(debounceTimer);
    dateFilter = '';
    queryInput = '';
    queryFilter = '';
    sourceFilter = '';
    artistFilter = '';
    albumFilter = '';
    trackFilter = '';
    targetSession = null;
    if (page.url.search) void goto(page.url.pathname, { replace: true, reset: false });
  }
</script>

{#if error}
  <p class="msg">{errorMessage}</p>
{:else}
  <PageHead eyebrow="history" title="Listening history" />
  <div class="dashboard">
    <section class="glass filters" aria-label="History filters">
      <form class="controls" onsubmit={onSearchSubmit}>
        {#each named as [label, value] (label)}
          <p class="field">
            <span class="label">{label}</span>
            <span class="value">{value}</span>
          </p>
        {/each}
        <label class="field">
          <span class="label">Date</span>
          <input
            type="date"
            aria-label="Date"
            value={dateFilter}
            onchange={(e) => {
              dateFilter = e.currentTarget.value;
              targetSession = null;
            }}
          />
        </label>
        <label class="field grow">
          <span class="label">Search</span>
          <input
            type="search"
            aria-label="Filter listens"
            placeholder="Track, artist, or album…"
            value={queryInput}
            oninput={(e) => onQueryInput(e.currentTarget.value)}
          />
        </label>
        <label class="field">
          <span class="label">Source</span>
          <select
            aria-label="Source"
            value={sourceFilter}
            onchange={(e) => (sourceFilter = e.currentTarget.value as '' | ListenSource)}
          >
            {#each SOURCES as s (s.value)}
              <option value={s.value}>{s.label}</option>
            {/each}
          </select>
        </label>
        {#if hasFilters}
          <button type="button" class="clear" onclick={clearFilters}>Clear filters</button>
        {/if}
      </form>
    </section>

    {#if loading && items.length === 0}
      <p class="msg">Loading…</p>
    {:else}
      <div class="list reloads" class:loading aria-busy={loading}>
        {#each sessions as session (session.id)}
          {@const isTarget = matchesSession(session, targetSession)}
          <section
            class="glass session"
            class:target={isTarget}
            data-session-target={isTarget ? 'true' : undefined}
          >
            <header class="session-head">
              <h2>
                {formatLongDate(session.start, tz)}
                <span class="span">
                  {formatTime(session.start, tz)}{#if session.start !== session.end}{' – '}{formatTime(session.end, tz)}{/if}
                </span>
              </h2>
              <p class="meta">
                {formatCount(session.items.length)} {session.items.length === 1 ? 'listen' : 'listens'}{#if session.seconds > 0}{' · '}{formatDuration(session.seconds)}{/if}
              </p>
            </header>
            <ul>
              {#each session.items as item (`${item.id ?? ''}:${item.played_at}:${item.track}`)}
                <li>
                  <span class="cover"><Cover src={item.image_url} alt="" size={40} /></span>
                  <a class="track" href={trackHref(base, item.artist, item.track)}>{item.track}</a>
                  <span class="sub">
                    <a class="artist" href={artistHref(base, item.artist)}>{item.artist}</a>
                    {#if item.album}
                      <span class="sep" aria-hidden="true">·</span>
                      <a class="album" href={albumHref(base, item.artist, item.album)}>{item.album}</a>
                    {/if}
                    {#if item.source && SOURCE_LABELS[item.source]}
                      <span class="source">{SOURCE_LABELS[item.source]}</span>
                    {/if}
                  </span>
                  <time>{formatTime(item.played_at, tz)}</time>
                </li>
              {/each}
            </ul>
          </section>
        {:else}
          <section class="glass empty-box">
            <p class="empty">No listens match these filters.</p>
          </section>
        {/each}

        {#if hasMore}
          <div class="pager">
            <button type="button" class="load-more" disabled={loadingMore} onclick={loadMore}>
              {loadingMore ? 'Loading…' : 'Load more'}
            </button>
          </div>
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .filters {
    padding: 1.4rem 1.5rem;
  }
  .clear {
    background: none;
    border: 0;
    padding: 0.55rem 0;
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 0.78rem;
    cursor: pointer;
  }
  .clear:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    gap: 0.85rem;
    align-items: end;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    margin: 0;
  }
  .value {
    padding: 0.45rem 0;
    font-size: 0.88rem;
    font-weight: 600;
    line-height: normal;
    overflow-wrap: anywhere;
  }
  .field.grow {
    flex: 1 1 14rem;
    min-width: 0;
  }
  .label {
    font-family: var(--font-mono);
    font-size: 0.72rem;
    color: var(--text-dim);
    text-transform: lowercase;
  }
  input,
  select {
    background: var(--surface0);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.45rem 0.75rem;
    font-family: var(--font-body);
    font-size: 0.88rem;
  }
  input:focus-visible,
  select:focus-visible {
    outline: none;
    box-shadow: 0 0 0 2px var(--accent-text);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 1.1rem;
  }
  .session {
    padding: 1.25rem 1.5rem;
  }
  .session.target {
    box-shadow: 0 0 0 2px var(--accent);
  }
  .session-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.4rem 1rem;
    margin-bottom: 0.85rem;
  }
  h2 {
    margin: 0;
    font-size: 1.05rem;
    color: var(--text);
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.5rem;
  }
  .span {
    font-family: var(--font-mono);
    font-size: 0.8rem;
    font-weight: 400;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }
  .meta {
    margin: 0;
    font-family: var(--font-mono);
    font-size: 0.78rem;
    color: var(--text-dim);
    font-variant-numeric: tabular-nums;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
  }
  li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas: 'cover track time' 'cover sub time';
    column-gap: 0.75rem;
    align-items: baseline;
    padding: 0.5rem 0.6rem;
    border-radius: var(--r-xs);
  }
  li:nth-child(odd) {
    background: var(--mantle);
  }
  .cover {
    grid-area: cover;
    display: flex;
    align-self: center;
    margin-right: 0.2rem;
  }
  a {
    color: inherit;
    text-decoration: none;
  }
  a:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .track {
    grid-area: track;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sub {
    grid-area: sub;
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.35rem;
    min-width: 0;
    overflow-wrap: anywhere;
    color: var(--text-muted);
    font-size: 0.84rem;
  }
  .sep {
    color: var(--text-dim);
  }
  .album {
    color: var(--text-dim);
  }
  .source {
    font-family: var(--font-mono);
    font-size: 0.68rem;
    padding: 0.08rem 0.4rem;
    border-radius: var(--r-xs);
    background: var(--surface0);
    color: var(--text-muted);
  }
  time {
    grid-area: time;
    align-self: center;
    color: var(--text-dim);
    font-family: var(--font-mono);
    font-size: 0.75rem;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .pager {
    display: flex;
    justify-content: center;
  }
  .load-more {
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.55rem 1.4rem;
    background: var(--surface0);
    color: var(--text);
    font-family: var(--font-body);
    font-size: 0.88rem;
    cursor: pointer;
    transition: background var(--dur-fast) var(--ease-out);
  }
  .load-more:hover:not(:disabled) {
    background: var(--surface1);
  }
  .load-more:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .empty-box {
    padding: 1.5rem;
  }
  .empty {
    margin: 0;
    color: var(--text-dim);
  }
  .msg {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
