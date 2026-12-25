<script lang="ts">
  import {
    statsApi,
    type AlbumRuns as AlbumRunsData,
    type Decades as DecadesData,
    type Discoveries as DiscoveriesData,
    type Genres as GenresData,
    type Habits as HabitsData,
    type Heatmap as HeatmapData,
    type Milestones as MilestonesData,
    type OnThisDayYear,
    type Records as RecordsData,
    type SortBy,
    type TasteEvolution as TasteEvolutionData
  } from '#lib/api/client.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { range, rangeQuery } from '#lib/stores/range.ts';
  import { sharedQuery } from '#lib/stores/sharedRange.ts';
  import OnThisDay from './OnThisDay.svelte';
  import Records from './Records.svelte';
  import Milestones from './Milestones.svelte';
  import Heatmap from './Heatmap.svelte';
  import HourWeekdayGrid from './HourWeekdayGrid.svelte';
  import Discoveries from './Discoveries.svelte';
  import Genres from './Genres.svelte';
  import Decades from './Decades.svelte';
  import AlbumRuns from './AlbumRuns.svelte';
  import TasteEvolution from './TasteEvolution.svelte';
  import HabitsSection from './HabitsSection.svelte';

  let { token }: { token?: string } = $props();

  const base = $derived(token ? `/s/${token}` : '');
  const tz = $derived(token ? null : ($auth.user?.timezone ?? 'UTC'));
  const allTime = $derived(!token && $range.kind === 'rolling' && $range.key === 'all');
  const q = $derived(token == null ? $rangeQuery : $sharedQuery);
  // Apart from the bucket, which no section here follows: it alone must not load the page again.
  const rangeParams = $derived(q.params);

  let onThisDay = $state<OnThisDayYear[]>([]);
  let records = $state<RecordsData | null>(null);
  let milestones = $state<MilestonesData | null>(null);
  let heatmap = $state<HeatmapData | null>(null);
  let hourWeekday = $state<number[][]>([]);
  let discoveries = $state<DiscoveriesData | null>(null);
  let genres = $state<GenresData | null>(null);
  let genreSort = $state<SortBy>('listens');
  let decades = $state<DecadesData | null>(null);
  let albumRuns = $state<AlbumRunsData | null>(null);
  let evolution = $state<TasteEvolutionData | null>(null);
  let habits = $state<HabitsData | null>(null);
  let evoBucket = $state<'month' | 'year'>('month');
  let error = $state(false);

  $effect(() => {
    const shared = token != null;
    const client = statsApi(token);
    const params = rangeParams;
    const skipDiscoveries = allTime;
    const gSort = genreSort;
    const genreParams = gSort === 'time' ? { ...params, sort: gSort } : params;
    const bucket = evoBucket;
    return loadDetail(
      shared,
      () => Promise.all([
        client.onThisDay(),
        client.records(params),
        shared ? Promise.resolve(null) : client.milestones(),
        client.heatmap(params),
        client.hourWeekday(params),
        skipDiscoveries ? Promise.resolve(null) : client.discoveries(params),
        client.genres(10, genreParams),
        client.decades(params),
        client.albumRuns(10, params),
        client.tasteEvolution(bucket, params),
        client.habits(params)
      ]),
      ([o, r, m, h, g, d, ge, de, ar, ev, hb]) => {
        onThisDay = o; records = r; milestones = m; heatmap = h; hourWeekday = g; discoveries = d;
        genres = ge; decades = de; albumRuns = ar; evolution = ev; habits = hb;
      },
      (st) => (error = st !== 'ok')
    );
  });
</script>

{#if error}
  <p class="msg">Could not load this page. Please try again.</p>
{:else if records && heatmap}
  <div class="dashboard">
    <OnThisDay years={onThisDay} {base} />
    <Records {records} {tz} {base} />
    {#if milestones}<Milestones {milestones} {base} {tz} />{/if}
    <Heatmap {heatmap} {base} />
    <HourWeekdayGrid grid={hourWeekday} {tz} />
    {#if genres && decades}
      <div class="row charts">
        <Genres {genres} {base} sort={genreSort} onSortChange={(s) => (genreSort = s)} />
        <Decades {decades} />
      </div>
    {/if}
    {#if evolution}
      <TasteEvolution {evolution} onBucketChange={(b) => (evoBucket = b)} />
    {/if}
    {#if habits}
      <HabitsSection {habits} {base} {tz} />
    {/if}
    {#if albumRuns}<AlbumRuns runs={albumRuns} {base} {tz} />{/if}
    {#if allTime}
      <section class="glass">
        <h2>Discoveries</h2>
        <p class="empty">Pick a range to see discoveries.</p>
      </section>
    {:else if discoveries}
      <Discoveries {discoveries} {base} {tz} />
    {/if}
  </div>
{/if}

<style>
  section {
    padding: 1.4rem 1.5rem;
  }
  h2 {
    font-size: 1.35rem;
    color: var(--text);
    margin: 0 0 1rem;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
  .msg {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
