<script lang="ts">
  import { page } from '$app/state';
  import {
    statsApi,
    type ArtistDetail, type Bucket, type MetricPoint, type RecentItem
  } from '#lib/api/client.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { rangeQuery } from '#lib/stores/range.ts';
  import { formatCount, durationStat, formatLongDate } from '#lib/format.ts';
  import { genreHref } from '#lib/links.ts';
  import { trackItems, albumItems, type ListItem } from '#lib/listItems.ts';
  import DetailHeader from './DetailHeader.svelte';
  import AreaTrend from './AreaTrend.svelte';
  import TopList from './TopList.svelte';
  import RecentList from './RecentList.svelte';
  import ListeningClock from './ListeningClock.svelte';
  import WeekdayChart from './WeekdayChart.svelte';

  let { token }: { token?: string } = $props();

  const base = $derived(token ? `/s/${token}` : '');
  const name = $derived(page.url.searchParams.get('artist') ?? '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));

  let detail = $state<ArtistDetail | null>(null);
  let metrics = $state<MetricPoint[]>([]);
  let tracks = $state<ListItem[]>([]);
  let albums = $state<ListItem[]>([]);
  let recent = $state<RecentItem[]>([]);
  let notFound = $state(false);
  let error = $state(false);
  let bucketOverride = $state<Bucket | null>(null);
  const activeBucket = $derived<Bucket>(bucketOverride ?? (token == null ? $rangeQuery.bucket : 'day'));

  $effect(() => {
    void $rangeQuery;
    bucketOverride = null;
  });

  $effect(() => {
    const shared = token != null;
    const client = statsApi(token);
    const q = shared ? undefined : $rangeQuery;
    const params = q?.params;
    const bucket = activeBucket;
    const artist = name;
    return loadDetail(
      shared,
      () => Promise.all([
        client.artist(artist, params),
        client.metricsOverTime(bucket, { ...params, artist }),
        client.topTracks(10, { ...params, artist }),
        client.topAlbums(10, { ...params, artist }),
        client.recent(12, { ...params, artist })
      ]),
      ([d, m, tr, al, rc]) => {
        detail = d; metrics = m; recent = rc;
        tracks = trackItems(tr, base);
        albums = albumItems(al, base);
      },
      (st) => {
        notFound = st === 'notFound';
        error = st === 'error';
        if (st === 'notFound') detail = null;
      }
    );
  });

  const trend = $derived(metrics.map((m) => ({ period: m.period, value: m.listens })));
  const hasTiming = $derived(
    Boolean(detail?.hours?.some((n) => n > 0) && detail?.weekdays?.some((n) => n > 0))
  );
</script>

{#if notFound}
  <p class="msg">Nothing found for {name}.</p>
{:else if error}
  <p class="msg">Could not load this page. Please try again.</p>
{:else if detail}
  <div class="dashboard">
    <DetailHeader
      title={detail.artist}
      query={detail.artist}
      match={{ type: 'artist', title: detail.artist }}
      image={detail.image_url}
      stats={[
        { label: 'Listens', value: detail.listens },
        { label: 'Time listened', ...durationStat(detail.listens, detail.seconds, detail.unknown_duration_listens) },
        { label: 'Rank', value: detail.rank == null ? '–' : `#${formatCount(detail.rank)}` },
        { label: 'First listen', value: formatLongDate(detail.first_listen, tz), compact: true },
        { label: 'Last listen', value: formatLongDate(detail.last_listen, tz), compact: true }
      ]}
    >
      {#snippet links()}
        {#if detail?.tags?.length}
          <span class="tag-pills">
            {#each detail.tags as tag (tag)}
              <a class="tag-pill" href={genreHref(base, tag)}>{tag}</a>
            {/each}
          </span>
        {/if}
      {/snippet}
      <AreaTrend
        title="Listens over time"
        points={trend}
        bucket={activeBucket}
        onBucketChange={(b) => (bucketOverride = b)}
      />
    </DetailHeader>
    {#if hasTiming && detail.hours && detail.weekdays}
      <div class="row charts">
        <ListeningClock hours={detail.hours} {tz} />
        <WeekdayChart days={detail.weekdays} />
      </div>
    {/if}
    <div class="row charts">
      <TopList title="Top Tracks" items={tracks} />
      <TopList title="Top Albums" items={albums} covers={true} />
    </div>
    <RecentList items={recent} {base} {tz} />
  </div>
{/if}

<style>
  .msg {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
  .tag-pills {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .tag-pill {
    font-size: 0.78rem;
    padding: 0.16rem 0.55rem;
    border-radius: 999px;
    background: var(--surface0);
    color: var(--text-muted);
    text-decoration: none;
  }
  .tag-pill:hover {
    background: var(--surface1);
    color: var(--accent-text);
  }
</style>
