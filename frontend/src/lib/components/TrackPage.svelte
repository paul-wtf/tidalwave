<script lang="ts">
  import { page } from '$app/state';
  import {
    statsApi,
    type Bucket, type TrackDetail, type MetricPoint, type RecentItem
  } from '#lib/api/client.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { rangeQuery } from '#lib/stores/range.ts';
  import { durationStat, formatCount, formatLongDate } from '#lib/format.ts';
  import { artistHref, albumHref } from '#lib/links.ts';
  import DetailHeader from './DetailHeader.svelte';
  import AreaTrend from './AreaTrend.svelte';
  import RecentList from './RecentList.svelte';
  import ListeningClock from './ListeningClock.svelte';
  import WeekdayChart from './WeekdayChart.svelte';

  let { token }: { token?: string } = $props();

  const base = $derived(token ? `/s/${token}` : '');
  const artistName = $derived(page.url.searchParams.get('artist') ?? '');
  const trackName = $derived(page.url.searchParams.get('track') ?? '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));

  let detail = $state<TrackDetail | null>(null);
  let metrics = $state<MetricPoint[]>([]);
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
    const artist = artistName;
    const track = trackName;
    return loadDetail(
      shared,
      () => Promise.all([
        client.track(artist, track, params),
        client.metricsOverTime(bucket, { ...params, artist, track }),
        client.recent(20, { ...params, artist, track })
      ]),
      ([d, m, rc]) => {
        detail = d; metrics = m; recent = rc;
      },
      (st) => {
        notFound = st === 'notFound';
        error = st === 'error';
        if (st === 'notFound') detail = null;
      }
    );
  });

  function formatTrackLen(sec: number): string {
    const mins = Math.floor(sec / 60);
    const rem = sec % 60;
    return `${mins}:${String(rem).padStart(2, '0')}`;
  }

  const trend = $derived(metrics.map((m) => ({ period: m.period, value: m.listens })));
  const hasTiming = $derived(
    Boolean(detail?.hours?.some((n) => n > 0) && detail?.weekdays?.some((n) => n > 0))
  );
</script>

{#if notFound}
  <p class="msg">Nothing found for {trackName}.</p>
{:else if error}
  <p class="msg">Could not load this page. Please try again.</p>
{:else if detail}
  <div class="dashboard">
    <DetailHeader
      title={detail.track}
      query={`${detail.artist} ${detail.track}`}
      match={{
        type: 'track',
        artist: detail.artist,
        title: detail.track,
        album: detail.album ?? undefined
      }}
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
        {#if detail!.album}
          · <a href={albumHref(base, detail!.artist, detail!.album)}>{detail!.album}</a>
        {/if}
        {#if detail?.duration_sec}
          · <span class="meta-chip">{formatTrackLen(detail.duration_sec)}</span>
        {/if}
        {#if detail?.loved}
          · <span class="loved-badge">Loved</span>
        {/if}
      {/snippet}
      <AreaTrend
        title="Listens over time"
        points={trend}
        bucket={activeBucket}
        onBucketChange={(b) => (bucketOverride = b)}
      />
    </DetailHeader>
    {#if detail.albums && detail.albums.length > 1}
      <section class="glass appearances">
        <h2>Appears on</h2>
        <ul>
          {#each detail.albums as a (a.album)}
            <li>
              <a href={albumHref(base, detail.artist, a.album)}>{a.album}</a>
              <span class="count">{formatCount(a.listens)}</span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
    {#if hasTiming && detail.hours && detail.weekdays}
      <div class="row charts">
        <ListeningClock hours={detail.hours} {tz} />
        <WeekdayChart days={detail.weekdays} />
      </div>
    {/if}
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
  .meta-chip {
    color: var(--text-dim);
  }
  .loved-badge {
    color: var(--pink, #f5c2e7);
    font-weight: 600;
  }
  .appearances {
    padding: 1.4rem 1.5rem;
  }
  .appearances h2 {
    font-size: 1.35rem;
    margin: 0 0 0.8rem;
  }
  .appearances ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  .appearances li {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
  }
  .appearances a {
    color: var(--text);
    text-decoration: none;
  }
  .appearances a:hover {
    color: var(--accent-text);
  }
  .count {
    color: var(--text-dim);
    font-family: var(--font-mono);
  }
</style>
