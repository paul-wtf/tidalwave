<script lang="ts">
  import {
    statsApi, ApiError,
    type Bucket, type Summary, type MetricPoint, type RecentItem,
    type ArtistCount, type TrackCount, type AlbumCount, type Sources
  } from '#lib/api/client.ts';
  import { auth, loadMe } from '#lib/stores/auth.ts';
  import { range, rangeLabel, rangeQuery } from '#lib/stores/range.ts';
  import { sharedRangeParams } from '#lib/stores/sharedRange.ts';
  import { durationStat, formatCount, formatDuration, formatLongDate } from '#lib/format.ts';
  import { artistItems, trackItems, albumItems, type ListItem } from '#lib/listItems.ts';
  import StatCard from './StatCard.svelte';
  import StatCardDialog from './StatCardDialog.svelte';
  import AreaTrend from './AreaTrend.svelte';
  import TopList from './TopList.svelte';
  import ListeningClock from './ListeningClock.svelte';
  import WeekdayChart from './WeekdayChart.svelte';
  import RecentList from './RecentList.svelte';
  import TrendWave from './TrendWave.svelte';
  import NowPlaying from './NowPlaying.svelte';

  // `token` switches to shared-link mode: data comes from the shared endpoints
  // (range fixed by the share) instead of the global range store.
  let { token, errorMessage = 'Could not load your stats. Please try again.' }:
    { token?: string; errorMessage?: string } = $props();

  const EMPTY: Summary = {
    total_listens: 0, distinct_artists: 0, distinct_tracks: 0, distinct_albums: 0, total_seconds: 0,
    unknown_duration_listens: 0
  };

  let summary = $state<Summary>(EMPTY);
  let metrics = $state<MetricPoint[]>([]);
  let rawArtists = $state<ArtistCount[]>([]);
  let artists = $state<ListItem[]>([]);
  let tracks = $state<ListItem[]>([]);
  let albums = $state<ListItem[]>([]);
  let hours = $state<number[]>(new Array(24).fill(0));
  let days = $state<number[]>(new Array(7).fill(0));
  let recent = $state<RecentItem[]>([]);
  let error = $state(false);
  let sources = $state<Sources | null>(null);
  let bucketOverride = $state<Bucket | null>(null);
  let cardOpen = $state(false);

  const base = $derived(token ? `/s/${token}` : '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));
  const activeBucket = $derived<Bucket>(bucketOverride ?? (token == null ? $rangeQuery.bucket : 'day'));

  $effect(() => {
    void $rangeQuery;
    bucketOverride = null;
  });

  function apply(
    s: Summary, m: MetricPoint[], ar: ArtistCount[], tr: TrackCount[], al: AlbumCount[],
    cl: number[], wd: number[], rc: RecentItem[]
  ) {
    summary = s;
    metrics = m;
    rawArtists = ar;
    artists = artistItems(ar, base);
    tracks = trackItems(tr, base);
    albums = albumItems(al, base);
    hours = cl; days = wd; recent = rc;
  }

  $effect(() => {
    const shared = token != null;
    const client = statsApi(token);
    const q = shared ? undefined : $rangeQuery;
    const params = shared ? $sharedRangeParams : q?.params;
    const bucket = activeBucket;
    (async () => {
      try {
        const [s, m, ar, tr, al, cl, wd, rc] = await Promise.all([
          client.summary(params, q?.compare), client.metricsOverTime(bucket, params),
          client.topArtists(5, params), client.topTracks(5, params), client.topAlbums(5, params),
          client.clock(params), client.weekday(params), client.recent(12, params)
        ]);
        apply(s, m, ar, tr, al, cl, wd, rc);
        error = false;
        sources = await client.sources(params).catch(() => null);
      } catch (e) {
        if (!shared && e instanceof ApiError && e.status === 401) await loadMe();
        else error = true;
      }
    })();
  });

  const listensTrend = $derived(metrics.map((m) => ({ period: m.period, value: m.listens })));
  const timeTrend = $derived(metrics.map((m) => ({ period: m.period, value: m.seconds })));
  const artistsTrend = $derived(metrics.map((m) => ({ period: m.period, value: m.artists })));
  function change(cur: number, prev: number | undefined): number | null {
    return token != null || !prev ? null : (cur - prev) / prev;
  }
  const SOURCE_NAMES: Record<string, string> = {
    spotify: 'Spotify',
    listenbrainz: 'ListenBrainz',
    apple_music: 'Apple Music',
    tidal: 'Tidal'
  };
  const importNote = $derived.by(() => {
    if (!sources || sources.imported === 0) return null;
    const names = sources.sources.map((s) => SOURCE_NAMES[s.source] ?? s.source);
    const from = names.length === 1 ? `a ${names[0]} import` : `${names.join(' and ')} imports`;
    if (sources.imported_before_lastfm > 0 && sources.lastfm_first) {
      const before = formatLongDate(sources.lastfm_first, tz);
      return `${formatCount(sources.imported_before_lastfm)} listens before ${before} come from ${from}.`;
    }
    return `${formatCount(sources.imported)} of these listens come from ${from}.`;
  });
  const prev = $derived(summary.previous);
</script>

{#if error}
  <p class="error">{errorMessage}</p>
{:else}
  <TrendWave values={metrics.map((m) => m.listens)} />
  <div class="dashboard">
    <NowPlaying {token} />
    <div class="row stats">
      <StatCard label="Songs listened" value={summary.total_listens}
        delta={change(summary.total_listens, prev?.total_listens)} />
      <StatCard
        label="Time listened"
        value={summary.total_seconds}
        format={formatDuration}
        delta={change(summary.total_seconds, prev?.total_seconds)}
        sub={durationStat(
          summary.total_listens, summary.total_seconds, summary.unknown_duration_listens
        ).sub}
      />
      <StatCard label="Artists" value={summary.distinct_artists}
        delta={change(summary.distinct_artists, prev?.distinct_artists)} />
      <StatCard label="Albums" value={summary.distinct_albums}
        delta={change(summary.distinct_albums, prev?.distinct_albums)} />
    </div>
    {#if importNote}
      <p class="source-note">
        {importNote}
        {#if token == null}<a href="/import">Imports</a>{/if}
      </p>
    {/if}
    <div class="row trends">
      <AreaTrend
        title="Listens over time"
        points={listensTrend}
        bucket={activeBucket}
        onBucketChange={(b) => (bucketOverride = b)}
      />
      <AreaTrend
        title="Time listened"
        points={timeTrend}
        formatValue={formatDuration}
        bucket={activeBucket}
        onBucketChange={(b) => (bucketOverride = b)}
      />
      <AreaTrend
        title="Artists over time"
        points={artistsTrend}
        bucket={activeBucket}
        onBucketChange={(b) => (bucketOverride = b)}
      />
    </div>
    <div class="row charts">
      <ListeningClock {hours} {tz} />
      <WeekdayChart {days} />
    </div>
    <div class="row tops">
      <TopList title="Top Artists" items={artists} href="{base}/artists" covers={true} />
      <TopList title="Top Tracks" items={tracks} href="{base}/tracks" />
      <TopList title="Top Albums" items={albums} href="{base}/albums" covers={true} />
    </div>
    <RecentList items={recent} {base} {tz} href="{base}/history" />
    {#if summary.total_listens > 0}
      <div class="card-bar">
        <button type="button" class="card-btn" onclick={() => (cardOpen = true)}>Share stat card</button>
      </div>
    {/if}
  </div>
  {#if cardOpen}
    <StatCardDialog
      data={{
        kind: 'summary',
        title: token ? 'Shared listening' : rangeLabel($range),
        subtitle: 'Listening summary',
        listens: summary.total_listens,
        seconds: summary.total_seconds,
        artists: summary.distinct_artists,
        tracks: summary.distinct_tracks,
        topArtists: rawArtists.map((a) => ({ name: a.artist, count: a.count }))
      }}
      onclose={() => (cardOpen = false)}
    />
  {/if}
{/if}

<style>
  .source-note {
    margin: -0.4rem 0 0;
    font-size: 0.78rem;
    color: var(--text-dim);
  }
  .source-note a {
    color: var(--text-muted);
    margin-left: 0.3rem;
  }
  .card-bar {
    display: flex;
    justify-content: flex-end;
  }
  .card-btn {
    font: inherit;
    font-size: 0.82rem;
    padding: 0.45rem 0.9rem;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface0);
    color: var(--text);
    cursor: pointer;
  }
  .card-btn:hover {
    background: var(--surface1);
  }
  .error {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
