<script lang="ts">
  import { page } from '$app/state';
  import {
    statsApi, type AlbumDetail, type AlbumRuns as AlbumRunsData, type Bucket, type MetricPoint
  } from '#lib/api/client.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { rangeQuery } from '#lib/stores/range.ts';
  import { durationStat, formatLongDate } from '#lib/format.ts';
  import { artistHref } from '#lib/links.ts';
  import { trackItems, type ListItem } from '#lib/listItems.ts';
  import DetailHeader from './DetailHeader.svelte';
  import AreaTrend from './AreaTrend.svelte';
  import TopList from './TopList.svelte';
  import AlbumRuns from './AlbumRuns.svelte';
  import ListeningClock from './ListeningClock.svelte';
  import WeekdayChart from './WeekdayChart.svelte';

  let { token }: { token?: string } = $props();

  const base = $derived(token ? `/s/${token}` : '');
  const artistName = $derived(page.url.searchParams.get('artist') ?? '');
  const albumName = $derived(page.url.searchParams.get('album') ?? '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));

  let detail = $state<AlbumDetail | null>(null);
  let metrics = $state<MetricPoint[]>([]);
  let tracks = $state<ListItem[]>([]);
  let runs = $state<AlbumRunsData | null>(null);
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
    const artist = artistName;
    const album = albumName;
    return loadDetail(
      shared,
      () => Promise.all([
        client.album(artist, album, params),
        client.metricsOverTime(bucket, { ...params, artist, album }),
        client.topTracks(100, { ...params, artist, album }),
        client.albumRuns(5, { ...params, artist, album })
      ]),
      ([d, m, tr, ar]) => {
        detail = d; metrics = m; runs = ar;
        tracks = trackItems(tr, base);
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
  <p class="msg">Nothing found for {albumName}.</p>
{:else if error}
  <p class="msg">Could not load this page. Please try again.</p>
{:else if detail}
  <div class="dashboard">
    <DetailHeader
      title={detail.album}
      query={`${detail.artist} ${detail.album}`}
      match={{ type: 'album', artist: detail.artist, title: detail.album }}
      image={detail.image_url}
      stats={[
        { label: 'Listens', value: detail.listens },
        { label: 'Time listened', ...durationStat(detail.listens, detail.seconds, detail.unknown_duration_listens) },
        { label: 'First listen', value: formatLongDate(detail.first_listen, tz), compact: true },
        { label: 'Last listen', value: formatLongDate(detail.last_listen, tz), compact: true }
      ]}
    >
      {#snippet links()}
        <a href={artistHref(base, detail!.artist)}>{detail!.artist}</a>
        {#if detail?.year != null}
          · <span class="meta-chip">{detail.year}</span>
        {/if}
        {#if detail?.track_count != null}
          · <span class="meta-chip">{detail.track_count} tracks</span>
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
    {#if runs && runs.total > 0}<AlbumRuns {runs} {base} {tz} single={true} />{/if}
    <TopList title="Tracks" items={tracks} initial={100} />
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
  .meta-chip {
    color: var(--text-dim);
  }
</style>
