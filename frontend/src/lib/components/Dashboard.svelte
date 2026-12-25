<script lang="ts">
  import { untrack } from 'svelte';
  import {
    statsApi,
    type Bucket, type Summary, type MetricPoint, type RecentItem,
    type ArtistCount, type TrackCount, type AlbumCount, type Sources, type StatsApi
  } from '#lib/api/client.ts';
  import { addDays, localDate, type Span } from '#lib/days.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { history } from '#lib/stores/history.ts';
  import { now, ticking } from '#lib/stores/now.ts';
  import {
    range, rangeLabel, rangeQuery, selectionSpan, type RangeSel
  } from '#lib/stores/range.ts';
  import {
    sharedQuery, sharedRange, sharedScope, type PageQuery, type SharedScope
  } from '#lib/stores/sharedRange.ts';
  import { selectedSpan } from '#lib/stores/shell.ts';
  import { formatCount, formatLongDate, formatPeriod } from '#lib/format.ts';
  import { artistItems, trackItems } from '#lib/listItems.ts';
  import {
    busiestLabel, changePart, durationNote, eyebrow, headline, headSide, hourText, metricText,
    overviewSentence, type Metric, type SentencePart
  } from '#lib/overview.ts';
  import { fillBuckets, previousBounds, previousLabel, ridgeSource, ridgeSpan } from '#lib/periods.ts';
  import { peakIndex } from '#lib/ridge.ts';
  import AlbumWall from './AlbumWall.svelte';
  import MetricSwitch from './MetricSwitch.svelte';
  import NowPlaying from './NowPlaying.svelte';
  import PageHead from './PageHead.svelte';
  import RankList from './RankList.svelte';
  import RecentStrip from './RecentStrip.svelte';
  import Rhythm from './Rhythm.svelte';
  import SectionHead from './SectionHead.svelte';
  import StatCardDialog from './StatCardDialog.svelte';

  // `token` switches to shared-link mode: data comes from the shared endpoints
  // (range fixed by the share) instead of the global range store.
  let { token, errorMessage = 'Could not load your stats. Please try again.' }:
    { token?: string; errorMessage?: string } = $props();

  type Period = { span: Span; points: MetricPoint[] };
  type Asked = {
    token?: string; query: PageQuery; sel: RangeSel; tz: string; now: Date;
    scope: SharedScope | null;
  };
  type Loaded = Asked & {
    summary: Summary;
    points: MetricPoint[];
    previous: Period[];
    artists: ArtistCount[];
    tracks: TrackCount[];
    albums: AlbumCount[];
    hours: number[];
    days: number[];
    recent: RecentItem[];
    /** The metric on screen when the data arrived; it decides the side of the headline for good. */
    arrivedAs: Metric;
  };

  let arrived = $state.raw<Loaded | null>(null);
  let sources = $state.raw<{ of: Loaded; found: Sources | null } | null>(null);
  let metric = $state<Metric>('listens');
  let error = $state(false);
  let cardOpen = $state(false);

  const base = $derived(token ? `/s/${token}` : '');
  const tz = $derived(token ? ($sharedScope?.tz ?? 'UTC') : ($auth.user?.timezone ?? 'UTC'));
  const today = $derived(localDate($now, tz));
  const q = $derived(token == null ? $rangeQuery : $sharedQuery);
  /** Old numbers stay while a new range loads, but never those of another share. */
  const loaded = $derived(arrived?.token === token ? arrived : null);
  const loading = $derived(loaded?.query !== q);

  /** A share is a selection like any other: its narrowed range, or all of its scope. */
  const sharedSel = (): RangeSel =>
    $sharedRange ? { kind: 'custom', ...$sharedRange } : { kind: 'rolling', key: 'all' };

  /**
   * What can be selected, and the timezone of its days. The scope of a share or the history may arrive
   * after the data.
   */
  function limitsOf({ scope, tz, now }: Asked): { bounds?: Span; tz: string } {
    if (token != null) {
      const known = scope ?? $sharedScope;
      return known ? { bounds: known.span, tz: known.tz } : { tz };
    }
    if ($history.state !== 'ready') return { tz };
    return { bounds: { from: $history.span.from, to: localDate(now, tz) }, tz };
  }

  /** The days of the numbers on screen; the strip already shows the new ones while they load. */
  const shownSpan = $derived.by(() => {
    if (!loaded || !loading) return $selectedSpan?.span ?? null;
    const { bounds, tz } = limitsOf(loaded);
    return bounds ? selectionSpan(loaded.sel, tz, loaded.now, bounds) : null;
  });

  function loadPrevious(client: StatsApi, asked: Asked): Promise<Period[]> {
    const { sel, now, query } = asked;
    const { bounds, tz } = limitsOf(asked);
    const span = ridgeSpan(sel, tz, now, bounds);
    // The scope of a share may not contain them.
    if (token != null || ridgeSource(span, query.bucket) === 'clock') return Promise.resolve([]);
    return Promise.all((previousBounds(sel, tz, now) ?? []).map(async (params) => ({
      span: { from: params.start!, to: addDays(params.end!, -1) },
      points: await client.metricsOverTime(query.bucket, params).catch(() => [])
    })));
  }

  $effect(() => {
    const client = statsApi(token);
    const { params, bucket, compare } = q;
    const asked = untrack((): Asked => ({
      token, query: q, sel: token == null ? $range : sharedSel(), tz, now: $now, scope: $sharedScope
    }));
    const previousPeriods = untrack(() => loadPrevious(client, asked));
    let stale = false;
    const stop = loadDetail(
      token != null,
      () => Promise.all([
        client.summary(params, compare), client.metricsOverTime(bucket, params), previousPeriods,
        client.topArtists(5, params), client.topTracks(5, params),
        // Twice as many as the wall shows, because it leaves out albums without a name.
        client.topAlbums(20, params),
        client.clock(params), client.weekday(params), client.recent(12, params)
      ]),
      ([summary, points, previous, artists, tracks, albums, hours, days, recent]) => {
        const data: Loaded = {
          ...asked, summary, points, previous, artists, tracks, albums, hours, days, recent,
          arrivedAs: metric
        };
        arrived = data;
        void client.sources(params).catch(() => null).then((found) => {
          if (!stale) sources = { of: data, found };
        });
      },
      (st) => (error = st !== 'ok')
    );
    return () => {
      stale = true;
      stop();
    };
  });

  const TOTALS = {
    listens: 'total_listens', seconds: 'total_seconds', artists: 'distinct_artists'
  } as const;
  const METRICS = Object.keys(TOTALS) as Metric[];

  const amount = (value: string, unit: string): SentencePart[] =>
    [{ text: value, strong: true }, { text: ` ${unit}` }];

  const head = $derived.by(() => {
    // An empty heading keeps its line, so that the first numbers do not push the page down.
    if (!loaded) return { statement: '\u00a0', sentence: [], meta: [] };
    const { summary, days, hours, artists } = loaded;
    const rest = METRICS.filter((m) => m !== metric).map((m) => {
      const { statement, unit } = headline(m, summary[TOTALS[m]]);
      return amount(statement, unit);
    });
    const albums = summary.distinct_albums;
    const change = token == null
      ? changePart(summary[TOTALS[metric]], summary.previous?.[TOTALS[metric]])
      : null;
    return {
      ...headline(metric, summary[TOTALS[metric]]),
      sentence: overviewSentence(days, hours, artists[0]?.artist ?? null, summary.total_listens),
      meta: [
        ...rest,
        amount(formatCount(albums), albums === 1 ? 'album' : 'albums'),
        ...(change ? [[change]] : [])
      ]
    };
  });

  type Buckets = { unit: Bucket; points: MetricPoint[]; previous: MetricPoint[][] };

  const hull = (points: MetricPoint[]): Span | null =>
    points.length
      ? { from: points[0].period.slice(0, 10), to: points[points.length - 1].period.slice(0, 10) }
      : null;

  /** Null when the ridge is drawn from the clock. */
  const buckets = $derived.by((): Buckets | null => {
    if (!loaded) return null;
    const { sel, now, query, points, previous } = loaded;
    const { bounds, tz } = limitsOf(loaded);
    const span = ridgeSpan(sel, tz, now, bounds) ?? hull(points);
    if (!span || ridgeSource(span, query.bucket) === 'clock') return null;
    return {
      unit: query.bucket,
      points: fillBuckets(points, query.bucket, span),
      previous: previous.map((p) => fillBuckets(p.points, query.bucket, p.span))
    };
  });

  const ridge = $derived.by(() => {
    // Without a series the head would keep the ridge of the share before this one.
    if (!loaded) return { series: [] };
    const { hours, arrivedAs, sel, tz, now } = loaded;
    if (!buckets) {
      const peak = peakIndex(hours);
      return {
        series: hours,
        max: Math.max(0, ...hours),
        marker: peak === null ? null
          : { index: peak, ...busiestLabel(String(peak), 'hour', hours[peak], 'listens') },
        tip: (i: number) => ({ label: hourText(i), value: metricText('listens', hours[i]) }),
        flip: headSide(hours)
      };
    }
    const { unit, points, previous } = buckets;
    const series = points.map((p) => p[metric]);
    const behind = previous.map((period) => {
      const values = period.map((p) => p[metric]);
      return values.some(Boolean) ? values : [];
    });
    const peak = peakIndex(series);
    return {
      series,
      behind,
      behindLabel: behind[0]?.length ? previousLabel(sel, tz, now) : undefined,
      max: Math.max(0, ...series, ...(behind[0] ?? [])),
      marker: peak === null ? null
        : { index: peak, ...busiestLabel(points[peak].period, unit, series[peak], metric, today) },
      tip: (i: number) => ({
        label: formatPeriod(points[i].period, unit), value: metricText(metric, series[i])
      }),
      flip: headSide(points.map((p) => p[arrivedAs]))
    };
  });

  const played = $derived(loaded !== null && loaded.summary.total_listens > 0);
  const unknownLengths = $derived(loaded && durationNote(
    loaded.summary.total_listens, loaded.summary.total_seconds, loaded.summary.unknown_duration_listens
  ));

  const SOURCE_NAMES: Record<string, string> = {
    spotify: 'Spotify',
    listenbrainz: 'ListenBrainz',
    apple_music: 'Apple Music',
    tidal: 'Tidal'
  };
  const importNote = $derived.by(() => {
    const found = sources?.found;
    if (!found || found.imported === 0) return null;
    const names = found.sources.map((s) => SOURCE_NAMES[s.source] ?? s.source);
    const from = names.length === 1 ? `a ${names[0]} import` : `${names.join(' and ')} imports`;
    if (found.imported_before_live > 0 && found.first_live) {
      const before = formatLongDate(found.first_live, token ? null : tz);
      return `${formatCount(found.imported_before_live)} listens before ${before} come from ${from}.`;
    }
    return `${formatCount(found.imported)} of these listens come from ${from}.`;
  });
</script>

{#snippet tools()}
  <MetricSwitch bind:metric />
  <button type="button" class="chip" onclick={() => (cardOpen = true)}>Stat card</button>
{/snippet}

{#if error}
  <p class="error">{errorMessage}</p>
{:else}
  <PageHead
    size="hero"
    eyebrow={eyebrow('overview', shownSpan, today)}
    {...head}
    {...ridge}
    {loading}
    tools={played ? tools : undefined}
  >
    <NowPlaying {token} />
    {#if unknownLengths}<p class="note">{unknownLengths}</p>{/if}
    {#if importNote}
      <!-- Until the sources of the new range are known, the old note only holds its place. -->
      <p class="note" style:visibility={sources?.of === loaded ? undefined : 'hidden'}>
        {importNote}
        {#if token == null}<a href="/import">Imports</a>{/if}
      </p>
    {/if}
  </PageHead>

  {#if loaded && played}
    <div class="body">
      <div class="tops">
        <section>
          <SectionHead title="Top albums" href="{base}/albums" />
          {#if loaded.albums.some((a) => a.album !== null)}
            <AlbumWall albums={loaded.albums} {base} />
          {:else}
            <p class="empty">No data yet.</p>
          {/if}
        </section>
        <div class="lists">
          <RankList title="Top artists" items={artistItems(loaded.artists, base)} href="{base}/artists" />
          <RankList title="Top tracks" items={trackItems(loaded.tracks, base)} href="{base}/tracks" />
        </div>
      </div>
      <Rhythm hours={loaded.hours} days={loaded.days} tz={token ? null : tz} />
      <RecentStrip items={loaded.recent} {base} href="{base}/history" now={$ticking} />
    </div>
  {/if}

  {#if cardOpen && loaded}
    <StatCardDialog
      data={{
        kind: 'summary',
        title: token ? 'Shared listening' : rangeLabel(loaded.sel),
        subtitle: 'Listening summary',
        listens: loaded.summary.total_listens,
        seconds: loaded.summary.total_seconds,
        artists: loaded.summary.distinct_artists,
        tracks: loaded.summary.distinct_tracks,
        topArtists: loaded.artists.map((a) => ({ name: a.artist, count: a.count }))
      }}
      onclose={() => (cardOpen = false)}
    />
  {/if}
{/if}

<style>
  .chip {
    height: 30px;
    padding: 0 11px;
    border: 0;
    border-radius: var(--r-xs);
    background: color-mix(in srgb, var(--base) 80%, transparent);
    color: var(--text);
    font: inherit;
    font-size: 12.5px;
    cursor: pointer;
  }
  .chip:hover {
    background: var(--surface0);
  }
  .note {
    margin: 8px 0 0;
    color: var(--text-dim);
    font-size: 12px;
  }
  .note a {
    margin-left: 0.3rem;
    color: var(--text-muted);
  }

  .body {
    container-type: inline-size;
    display: flex;
    flex-direction: column;
    gap: 44px;
    max-width: 1240px;
    margin: 0 auto;
    padding: 30px 44px 56px;
  }
  .tops {
    display: grid;
    gap: 44px;
  }
  .tops > * {
    min-width: 0;
  }
  .lists {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 30px 44px;
    align-content: start;
  }
  .empty {
    margin: 0;
    color: var(--text-dim);
  }
  /* The full wall is 738 px wide; beside it, a list needs about 320 px to keep its names readable. */
  @container (min-width: 1100px) {
    .tops {
      grid-template-columns: 738px minmax(0, 1fr);
    }
  }
  @media (max-width: 899px) {
    .body {
      padding: 22px 18px 40px;
    }
  }

  .error {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
