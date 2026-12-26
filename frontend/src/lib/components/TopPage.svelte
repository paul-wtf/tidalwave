<script lang="ts">
  import { untrack } from 'svelte';
  import {
    statsApi, type AlbumCount, type MetricPoint, type SortBy, type Summary
  } from '#lib/api/client.ts';
  import { listSentence } from '#lib/detailHead.ts';
  import { loadDetail } from '#lib/detailLoader.ts';
  import { formatDuration } from '#lib/format.ts';
  import { albumItems, artistItems, isNamed, trackItems, type ListItem } from '#lib/listItems.ts';
  import { eyebrow, type SentencePart } from '#lib/overview.ts';
  import { pageRange } from '#lib/pageRange.svelte.ts';
  import { listensRidge, type Asked } from '#lib/pageRange.ts';
  import { sameAnswer } from '#lib/sameAnswer.ts';
  import { SwitchedBlock } from '#lib/switchedBlock.svelte.ts';
  import ArtistRace from './ArtistRace.svelte';
  import CollageDialog from './CollageDialog.svelte';
  import PageHead from './PageHead.svelte';
  import RankList from './RankList.svelte';

  // `token` switches to shared-link mode (data from the shared endpoints).
  let { kind, token, errorMessage = 'Could not load your stats. Please try again.' }:
    { kind: 'artists' | 'tracks' | 'albums'; token?: string; errorMessage?: string } = $props();

  type Loaded = Asked & { summary: Summary; points: MetricPoint[]; hours: number[] };
  type List = { items: ListItem[]; albums: AlbumCount[] };

  const TITLES = { artists: 'Artists', tracks: 'Tracks', albums: 'Albums' };
  const COUNTS = {
    artists: 'distinct_artists', tracks: 'distinct_tracks', albums: 'distinct_albums'
  } as const;
  const LIMIT = 100;

  let arrived = $state.raw<Loaded | null>(null);
  let failed = $state.raw<{ token?: string } | null>(null);
  let mode = $state<'list' | 'race'>('list');
  let collageOpen = $state(false);
  const list = new SwitchedBlock<SortBy, List>('listens');

  const view = pageRange(() => token);
  /** Old rows stay while a new range loads, but never those of another share. */
  const loaded = $derived(arrived?.token === token ? arrived : null);
  const loading = $derived(loaded?.query !== view.query);
  const shown = $derived(loaded && list.shown);
  const listLoading = $derived(loading || shown?.position !== list.wanted);
  const nothingPlayed = $derived(loaded?.summary.total_listens === 0);
  const racing = $derived(kind === 'artists' && mode === 'race');

  const numbersOf = sameAnswer<[List, Summary, number[]]>();

  $effect(() => {
    const client = statsApi(token);
    const shared = token != null;
    const base = shared ? `/s/${token}` : '';
    const { params, bucket } = view.query;
    const asked = untrack(view.ask);
    const of = kind;
    const sort = list.begin();
    const askList = async (by: SortBy): Promise<List> => {
      const sorted = by === 'time' ? { ...params, sort: by } : params;
      if (of === 'artists') {
        return { items: artistItems(await client.topArtists(LIMIT, sorted), base, by), albums: [] };
      }
      if (of === 'tracks') {
        return { items: trackItems(await client.topTracks(LIMIT, sorted), base, by), albums: [] };
      }
      const albums = await client.topAlbums(LIMIT, sorted);
      return { items: albumItems(albums, base, by), albums };
    };
    const fail = () => (failed = { token: asked.token });
    return loadDetail(
      shared,
      () => Promise.all([
        client.metricsOverTime(bucket, params),
        numbersOf([token, params, of, sort], () => Promise.all([
          askList(sort), client.summary(params), client.clock(params)
        ]))
      ]),
      ([points, [rows, summary, hours]]) => {
        arrived = { ...asked, summary, points, hours };
        list.take(sort, rows, shared, askList, fail);
      },
      (state) => {
        if (state === 'ok') failed = null;
        else fail();
      }
    );
  });

  const sentence = $derived.by((): SentencePart[] => {
    // Keeps its line, so that the first numbers do not push the tools down on a phone.
    if (!loaded || !shown) return [{ text: '\u00a0' }];
    const { items, albums } = shown.data;
    const count = loaded.summary[COUNTS[kind]];
    if (count === 0 && items.length) return [{ text: 'No album names in this range.' }];
    const top = kind === 'albums' ? items[albums.findIndex(isNamed)] : items[0];
    return listSentence(kind, count, top?.label ?? null, shown.position);
  });

  // Without a series the head would keep the ridge of the share before this one.
  const ridge = $derived(
    loaded ? listensRidge(loaded.points, loaded.hours, loaded, view.limits(loaded)) : { series: [] }
  );
</script>

{#snippet tools()}
  {#if kind === 'artists'}
    <div class="segments" role="group" aria-label="View">
      {#each [['list', 'List'], ['race', 'Race']] as const as [value, label] (value)}
        <button type="button" aria-pressed={mode === value} onclick={() => (mode = value)}>{label}</button>
      {/each}
    </div>
  {/if}
  <div class="segments" role="group" aria-label="Sort by">
    {#each [['listens', 'Listens'], ['time', 'Time']] as const as [value, label] (value)}
      <button type="button" aria-pressed={list.wanted === value} onclick={() => list.choose(value)}>{label}</button>
    {/each}
  </div>
  {#if kind === 'albums'}
    <button
      type="button"
      class="chip"
      disabled={!shown?.data.albums.some(isNamed)}
      onclick={() => (collageOpen = true)}
    >Collage</button>
  {/if}
{/snippet}

{#if failed && failed.token === token}
  <p class="page-message">{errorMessage}</p>
{:else}
  <PageHead
    size="small"
    height={350}
    eyebrow={eyebrow(kind, view.shownSpan(loaded, loading), view.today)}
    title={TITLES[kind]}
    {sentence}
    {...ridge}
    {loading}
    {tools}
  />

  {#if !nothingPlayed}
    <div class="page-body">
      {#if racing}
        {#key token}<ArtistRace {token} sort={list.wanted} />{/key}
      {:else if shown}
        <div class="reloads" class:loading={listLoading} aria-busy={listLoading}>
          <RankList
            title="Top {kind}"
            items={shown.data.items}
            cover={44}
            formatValue={shown.position === 'time' ? formatDuration : undefined}
            platforms
          />
        </div>
      {/if}
    </div>
  {/if}

  {#if collageOpen && shown}
    <CollageDialog albums={shown.data.albums} onclose={() => (collageOpen = false)} />
  {/if}
{/if}
