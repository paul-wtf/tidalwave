<script lang="ts">
  import { untrack } from 'svelte';
  import {
    statsApi,
    type AlbumRuns as AlbumRunsData,
    type Decades as DecadesData,
    type Discoveries as DiscoveriesData,
    type Genres as GenresData,
    type Habits as HabitsData,
    type Heatmap as HeatmapData,
    type MetricPoint,
    type Milestones as MilestonesData,
    type OnThisDayYear,
    type Records as RecordsData,
    type SortBy,
    type TasteEvolution as TasteEvolutionData
  } from '#lib/api/client.ts';
  import { localDate } from '#lib/days.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { formatCount, formatPeriod } from '#lib/format.ts';
  import {
    heatmapBounds, heatmapSelection, insightsMeta, latestOnThisDay, recordsSentence, streakStatement
  } from '#lib/insightsHead.ts';
  import { eyebrow, hourText, metricText } from '#lib/overview.ts';
  import {
    askedSpan, limitsOf, ridgeBuckets, ridgeDays, sharedSel, type Asked, type Late
  } from '#lib/pageRange.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { history } from '#lib/stores/history.ts';
  import { now } from '#lib/stores/now.ts';
  import { range, rangeQuery } from '#lib/stores/range.ts';
  import { sharedQuery, sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
  import { selectedSpan } from '#lib/stores/shell.ts';
  import { SwitchedBlock } from '#lib/switchedBlock.svelte.ts';
  import AlbumRuns from './AlbumRuns.svelte';
  import Chapter from './Chapter.svelte';
  import Decades from './Decades.svelte';
  import Discoveries from './Discoveries.svelte';
  import Genres from './Genres.svelte';
  import Heatmap from './Heatmap.svelte';
  import HourWeekdayGrid from './HourWeekdayGrid.svelte';
  import Milestones from './Milestones.svelte';
  import OnThisDay from './OnThisDay.svelte';
  import PageHead from './PageHead.svelte';
  import Sessions from './Sessions.svelte';
  import TasteEvolution from './TasteEvolution.svelte';

  let { token }: { token?: string } = $props();

  type Loaded = Asked & {
    allTime: boolean;
    onThisDay: OnThisDayYear[];
    records: RecordsData;
    milestones: MilestonesData | null;
    heatmap: HeatmapData;
    hourWeekday: number[][];
    discoveries: DiscoveriesData | null;
    decades: DecadesData;
    albumRuns: AlbumRunsData;
    habits: HabitsData;
  };
  /** Without values when they could not be loaded. */
  type Ridge = Asked & { values: { points: MetricPoint[]; hours: number[] } | null };

  let arrived = $state.raw<Loaded | null>(null);
  let ridge = $state.raw<Ridge | null>(null);
  let error = $state(false);
  const genres = new SwitchedBlock<SortBy, GenresData>('listens');
  const evolution = new SwitchedBlock<'month' | 'year', TasteEvolutionData>('month');

  const base = $derived(token ? `/s/${token}` : '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));
  const zone = $derived(tz ?? $sharedScope?.tz ?? 'UTC');
  const today = $derived(localDate($now, zone));
  const q = $derived(token == null ? $rangeQuery : $sharedQuery);
  // Apart from the bucket, which only the ridge follows: it alone must not load the page again.
  const params = $derived(q.params);
  /** Old numbers stay while a new range loads, but never those of another share. */
  const loaded = $derived(arrived?.token === token ? arrived : null);
  const loading = $derived(!loaded || loaded.query.params !== params);

  const late = $derived<Late>({ scope: $sharedScope, history: $history });

  const ask = (): Asked => ({
    token, query: q, sel: token == null ? $range : sharedSel($sharedRange), tz: zone, now: $now,
    scope: $sharedScope
  });

  $effect(() => {
    const client = statsApi(token);
    const shared = token != null;
    const asked = untrack(ask);
    const allTime = !shared && asked.sel.kind === 'rolling' && asked.sel.key === 'all';
    const rangeParams = params;
    const days = untrack(() => ridgeDays(asked, limitsOf(asked, late)));
    const [sort, bucket] = [genres.begin(), evolution.begin()];
    const askGenres = (by: SortBy) =>
      client.genres(10, by === 'time' ? { ...rangeParams, sort: by } : rangeParams);
    const askEvolution = (by: 'month' | 'year') => client.tasteEvolution(by, rangeParams);
    return loadDetail(
      shared,
      () => Promise.all([
        client.onThisDay(),
        client.records(rangeParams),
        shared ? null : client.milestones(),
        client.heatmap(days ? heatmapBounds(days) : rangeParams),
        client.hourWeekday(rangeParams),
        allTime ? null : client.discoveries(rangeParams),
        askGenres(sort),
        client.decades(rangeParams),
        client.albumRuns(10, rangeParams),
        askEvolution(bucket),
        client.habits(rangeParams)
      ]),
      ([
        onThisDay, records, milestones, heatmap, hourWeekday, discoveries, genreData, decades,
        albumRuns, evolutionData, habits
      ]) => {
        arrived = {
          ...asked, allTime, onThisDay, records, milestones, heatmap, hourWeekday, discoveries,
          decades, albumRuns, habits
        };
        genres.take(sort, genreData, shared, askGenres);
        evolution.take(bucket, evolutionData, shared, askEvolution);
      },
      (st) => (error = st !== 'ok')
    );
  });

  $effect(() => {
    const client = statsApi(token);
    const { params, bucket } = q;
    const asked = untrack(ask);
    return loadDetail(
      token != null,
      () => Promise.all([client.metricsOverTime(bucket, params), client.clock(params)]),
      ([points, hours]) => (ridge = { ...asked, values: { points, hours } }),
      (state) => {
        if (state !== 'ok') ridge = { ...asked, values: null };
      }
    );
  });

  let settled: Ridge | null = null;
  /** A ridge that is there before the numbers of its range waits for them. */
  const drawn = $derived.by(() => {
    if (ridge && loaded && ridge.token === token && ridge.query.params === loaded.query.params) {
      settled = ridge;
    }
    return settled?.token === token ? settled : null;
  });

  const ridgeProps = $derived.by(() => {
    if (!drawn?.values) return { series: [] };
    const { points, hours } = drawn.values;
    const unit = drawn.query.bucket;
    const buckets = ridgeBuckets(points, drawn, limitsOf(drawn, late));
    const series = buckets ? buckets.map((p) => p.listens) : hours;
    return {
      series,
      tip: (i: number) => ({
        label: buckets ? formatPeriod(buckets[i].period, unit) : hourText(i),
        value: metricText('listens', series[i])
      })
    };
  });

  /** The days of the numbers on screen; the strip already shows the new ones while they load. */
  const shownSpan = $derived(
    loaded && loading ? askedSpan(loaded, limitsOf(loaded, late)) : ($selectedSpan?.span ?? null)
  );

  const head = $derived.by(() => {
    // An empty heading keeps its line, so that the first numbers do not push the page down.
    if (!loaded) return { statement: '\u00a0' };
    const { records, milestones } = loaded;
    return {
      ...(streakStatement(records) ?? { title: 'Insights' }),
      sentence: recordsSentence(records, base, today),
      meta: insightsMeta(records, milestones, base, tz, today)
    };
  });
  const memory = $derived(loaded && latestOnThisDay(loaded.onThisDay));

  const selection = $derived.by(() => {
    const days = loaded && ridgeDays(loaded, limitsOf(loaded, late));
    const chosen = days && heatmapSelection(days);
    if (!chosen) return null;
    const { start, end } = loaded.heatmap;
    // A share may hold no days outside the selection to tell it from.
    return chosen.from <= start && end <= chosen.to ? null : chosen;
  });

  let scrolled: { token?: string } | null = null;
  $effect(() => {
    if (!loaded || (scrolled && scrolled.token === loaded.token)) return;
    scrolled = { token: loaded.token };
    // The browser looked for the target before the page had it; it would scroll to it and focus it.
    const target = document.getElementById(location.hash.slice(1));
    target?.scrollIntoView({ behavior: 'instant' });
    if (document.activeElement === document.body) target?.focus({ preventScroll: true });
  });
</script>

{#snippet onThisDay()}
  {#if memory}
    {@const top = memory.top_tracks[0]}
    <a class="memory" href="#on-this-day">
      <span class="when">on this day · {memory.year}</span>
      <b>{formatCount(memory.listens)} {memory.listens === 1 ? 'listen' : 'listens'}</b>
      {#if top}
        <span class="track">{top.track}</span>
        <span>{top.artist}</span>
      {/if}
    </a>
  {/if}
{/snippet}

{#if error}
  <p class="msg">Could not load this page. Please try again.</p>
{:else}
  <PageHead
    size="small"
    height={350}
    eyebrow={eyebrow('insights', shownSpan, today)}
    {...head}
    {...ridgeProps}
    loading={loading || drawn?.query !== q}
    side={memory ? onThisDay : undefined}
  />

  {#if loaded}
    <div class="body">
      <Chapter id="time" title="Time" subtitle="when you listen">
        <Heatmap heatmap={loaded.heatmap} {base} {selection} />
        <div class="pair">
          <HourWeekdayGrid grid={loaded.hourWeekday} {tz} />
          <Sessions habits={loaded.habits} {base} {tz} />
        </div>
        {#if loaded.onThisDay.length > 0}<OnThisDay years={loaded.onThisDay} {base} />{/if}
      </Chapter>

      <Chapter id="taste" title="Taste" subtitle="what you listen to">
        <div class="pair even">
          {#if genres.shown}
            <Genres
              genres={genres.shown.data}
              {base}
              sort={genres.shown.position}
              onSortChange={(sort) => genres.choose(sort)}
              card={false}
            />
          {/if}
          <Decades decades={loaded.decades} card={false} />
        </div>
        {#if evolution.shown}
          <TasteEvolution
            evolution={evolution.shown.data}
            onBucketChange={(bucket) => evolution.choose(bucket)}
          />
        {/if}
        <Discoveries
          discoveries={loaded.discoveries}
          {base}
          {tz}
          allTime={loaded.allTime}
          monthly={loaded.habits.monthly_discovery}
        />
      </Chapter>

      <Chapter id="marks" title="Marks" subtitle="what you reached">
        <div class:pair={loaded.milestones}>
          {#if loaded.milestones}<Milestones milestones={loaded.milestones} {base} {tz} />{/if}
          <AlbumRuns runs={loaded.albumRuns} {base} {tz} card={false} />
        </div>
      </Chapter>
    </div>
  {/if}
{/if}

<style>
  .memory {
    display: grid;
    width: 220px;
    max-width: 100%;
    padding: 10px 14px;
    border-radius: var(--r-sm);
    background: color-mix(in srgb, var(--base) 85%, transparent);
    color: var(--text-muted);
    font-size: 12.5px;
    line-height: 1.4;
    text-decoration: none;
  }
  .memory:is(:hover, :focus-visible) {
    background: var(--surface0);
  }
  /* The quieter text colours do not reach 4.5:1 on this background. */
  .memory:is(:hover, :focus-visible) > * {
    color: var(--text);
  }
  .memory > * {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .when {
    color: var(--text-dim);
    font-size: 11px;
  }
  .memory b {
    color: var(--text);
    font-size: 14.5px;
  }
  .track {
    color: var(--text);
  }

  .body {
    container-type: inline-size;
    display: flex;
    flex-direction: column;
    gap: 72px;
    max-width: 1240px;
    margin: 0 auto;
    padding: 30px 44px 56px;
  }
  .pair {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 30px 44px;
  }
  /* Below this the names in the narrower column break after a word or two. */
  @container (min-width: 820px) {
    .pair {
      grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr);
    }
    .pair.even {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 899px) {
    .body {
      gap: 56px;
      padding: 22px 18px 40px;
    }
  }

  .msg {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
