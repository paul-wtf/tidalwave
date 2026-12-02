<script lang="ts">
  import { statsApi, ApiError, type AlbumCount, type Bucket, type MetricPoint, type SortBy } from '#lib/api/client.ts';
  import { loadMe } from '#lib/stores/auth.ts';
  import { rangeQuery } from '#lib/stores/range.ts';
  import { sharedRangeParams } from '#lib/stores/sharedRange.ts';
  import { formatDuration } from '#lib/format.ts';
  import { artistItems, trackItems, albumItems, type ListItem } from '#lib/listItems.ts';
  import TopList from './TopList.svelte';
  import AreaTrend from './AreaTrend.svelte';
  import CollageDialog from './CollageDialog.svelte';
  import ArtistRace from './ArtistRace.svelte';

  // `token` switches to shared-link mode (data from the shared endpoints).
  let { kind, token, errorMessage = 'Could not load your stats. Please try again.' }:
    { kind: 'artists' | 'tracks' | 'albums'; token?: string; errorMessage?: string } = $props();

  const TITLES = { artists: 'Top Artists', tracks: 'Top Tracks', albums: 'Top Albums' };
  const TRENDS = { artists: 'Artists over time', tracks: 'Listens over time', albums: 'Albums over time' };

  let items = $state<ListItem[]>([]);
  const base = $derived(token ? `/s/${token}` : '');
  let metrics = $state<MetricPoint[]>([]);
  let error = $state(false);
  let albums = $state<AlbumCount[]>([]);
  let collageOpen = $state(false);
  let view = $state<'list' | 'race'>('list');
  let sort = $state<SortBy>('listens');
  let bucketOverride = $state<Bucket | null>(null);
  const racing = $derived(kind === 'artists' && view === 'race');
  const activeBucket = $derived<Bucket>(bucketOverride ?? (token == null ? $rangeQuery.bucket : 'day'));

  $effect(() => {
    void $rangeQuery;
    bucketOverride = null;
  });

  $effect(() => {
    const shared = token != null;
    const client = statsApi(token);
    const q = shared ? undefined : $rangeQuery;
    const baseParams = shared ? $sharedRangeParams : q?.params;
    const s = sort;
    const listParams = s === 'time' ? { ...baseParams, sort: s } : baseParams;
    const bucket = activeBucket;
    const k = kind;
    (async () => {
      try {
        const metricsPromise = client.metricsOverTime(bucket, baseParams);
        if (k === 'artists') {
          items = artistItems(await client.topArtists(100, listParams), base, s);
        } else if (k === 'tracks') {
          items = trackItems(await client.topTracks(100, listParams), base, s);
        } else {
          albums = await client.topAlbums(100, listParams);
          items = albumItems(albums, base, s);
        }
        metrics = await metricsPromise;
        error = false;
      } catch (e) {
        if (!shared && e instanceof ApiError && e.status === 401) await loadMe();
        else error = true;
      }
    })();
  });

  const trend = $derived(
    metrics.map((m) => ({
      period: m.period,
      value: kind === 'artists' ? m.artists : kind === 'albums' ? m.albums : m.listens
    }))
  );
</script>

{#if error}
  <p class="error">{errorMessage}</p>
{:else}
  <div class="dashboard">
    <div class="toolbar">
      {#if kind === 'artists'}
        <div class="views" role="group" aria-label="View">
          {#each ['list', 'race'] as const as v (v)}
            <button type="button" class="view" aria-pressed={view === v} onclick={() => (view = v)}>
              {v === 'list' ? 'List' : 'Race'}
            </button>
          {/each}
        </div>
      {/if}
      <div class="views" role="group" aria-label="Sort by">
        {#each ['listens', 'time'] as const as s (s)}
          <button type="button" class="view" aria-pressed={sort === s} onclick={() => (sort = s)}>
            {s === 'listens' ? 'Listens' : 'Time'}
          </button>
        {/each}
      </div>
    </div>
    {#if racing}
      <ArtistRace {token} {sort} />
    {:else}
      <AreaTrend
        title={TRENDS[kind]}
        points={trend}
        bucket={activeBucket}
        onBucketChange={(b) => (bucketOverride = b)}
      />
      <TopList
        title={TITLES[kind]}
        items={items}
        initial={1000}
        covers={kind !== 'tracks'}
        formatValue={sort === 'time' ? formatDuration : undefined}
      >
        {#snippet actions()}
          {#if kind === 'albums'}
            <button
              type="button"
              class="collage"
              disabled={!albums.some((a) => a.album != null)}
              onclick={() => (collageOpen = true)}
            >Collage</button>
          {/if}
        {/snippet}
      </TopList>
    {/if}
  </div>
  {#if collageOpen}
    <CollageDialog {albums} onclose={() => (collageOpen = false)} />
  {/if}
{/if}

<style>
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
  }
  .views {
    display: flex;
    gap: 0.4rem;
  }
  .view {
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.4rem 0.95rem;
    background: var(--base);
    color: var(--text-muted);
    font-family: var(--font-body);
    font-size: 0.82rem;
    cursor: pointer;
    transition:
      background var(--dur-fast) var(--ease-out),
      color var(--dur-fast) var(--ease-out);
  }
  .view:hover {
    color: var(--text);
  }
  .view[aria-pressed='true'] {
    background: var(--surface0);
    color: var(--text);
  }
  .collage {
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.4rem 0.85rem;
    background: var(--surface0);
    color: var(--text);
    font-size: 0.82rem;
    cursor: pointer;
    transition: background var(--dur-fast) var(--ease-out);
  }
  .collage:hover:not(:disabled) {
    background: var(--surface1);
  }
  .collage:disabled {
    opacity: 0.55;
    cursor: default;
  }
  .error {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
