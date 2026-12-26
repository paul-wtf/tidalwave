<script lang="ts">
  import { untrack } from 'svelte';
  import { page } from '$app/state';
  import {
    statsApi,
    type AlbumCount, type ArtistDetail, type MetricPoint, type RecentItem, type TrackCount
  } from '#lib/api/client.ts';
  import { detailSentence } from '#lib/detailHead.ts';
  import { loadDetail, type DetailState } from '#lib/detailLoader.ts';
  import { genreHref, historyHref } from '#lib/links.ts';
  import { albumItems, isNamed, trackItems } from '#lib/listItems.ts';
  import { durationNote } from '#lib/overview.ts';
  import { pageRange } from '#lib/pageRange.svelte.ts';
  import { listensRidge, type Asked } from '#lib/pageRange.ts';
  import { ticking } from '#lib/stores/now.ts';
  import DetailHead from './DetailHead.svelte';
  import FeaturedAlbum from './FeaturedAlbum.svelte';
  import RankList from './RankList.svelte';
  import RecentStrip from './RecentStrip.svelte';
  import Rhythm from './Rhythm.svelte';
  import SectionHead from './SectionHead.svelte';

  let { token }: { token?: string } = $props();

  type Loaded = Asked & {
    name: string;
    detail: ArtistDetail;
    points: MetricPoint[];
    tracks: TrackCount[];
    albums: AlbumCount[];
    recent: RecentItem[];
  };

  let arrived = $state.raw<Loaded | null>(null);
  let outcome = $state.raw<{ token?: string; name: string; state: DetailState } | null>(null);

  const base = $derived(token ? `/s/${token}` : '');
  const name = $derived(page.url.searchParams.get('artist') ?? '');
  const view = pageRange(() => token);
  /** Old numbers stay while new ones load, but never those of another share. */
  const loaded = $derived(arrived?.token === token ? arrived : null);
  const failure = $derived(outcome?.token === token && outcome?.state !== 'ok' ? outcome : null);
  const loading = $derived(loaded?.query !== view.query || loaded.name !== name);

  $effect(() => {
    const client = statsApi(token);
    const { params, bucket } = view.query;
    const asked = { ...untrack(view.ask), name };
    const filter = { ...params, artist: name };
    return loadDetail(
      token != null,
      () => Promise.all([
        client.artist(name, params),
        client.metricsOverTime(bucket, filter),
        client.topTracks(10, filter),
        client.topAlbums(10, filter),
        client.recent(12, filter)
      ]),
      ([detail, points, tracks, albums, recent]) => {
        arrived = { ...asked, detail, points, tracks, albums, recent };
      },
      (state) => (outcome = { token: asked.token, name: asked.name, state })
    );
  });

  const ridge = $derived(
    loaded && listensRidge(loaded.points, loaded.detail.hours ?? null, loaded, view.limits(loaded))
  );

  // The artist is the title of the page, so the rows leave the name out.
  const tracks = $derived.by(() => {
    const all = loaded?.tracks ?? [];
    return trackItems(all, base).map((item, i) => ({ ...item, label: all[i].track }));
  });
  const albums = $derived.by(() => {
    const all = loaded?.albums ?? [];
    const top = all.findIndex(isNamed);
    const rows = albumItems(all, base).map((item, i) => (
      { ...item, label: all[i].album ?? 'Unknown album', rank: i + 1 }
    ));
    return {
      featured: all.find(isNamed),
      rank: top + 1,
      rest: rows.filter((_, i) => i !== top),
      max: Math.max(0, ...all.map((a) => a.count))
    };
  });
</script>

{#if failure?.state === 'notFound'}
  <p class="msg">Nothing found for {failure.name}.</p>
{:else if failure}
  <p class="msg">Could not load this page. Please try again.</p>
{:else if loaded}
  {@const { detail, recent } = loaded}
  {@const { artist, listens, seconds, rank, hours, weekdays } = detail}

  {#snippet tags()}
    {#each detail.tags ?? [] as tag (tag)}<a href={genreHref(base, tag)}>{tag}</a>{/each}
  {/snippet}

  <DetailHead
    kind="artist"
    name={artist}
    image={detail.image_url}
    query={artist}
    match={{ type: 'artist', title: artist }}
    span={view.shownSpan(loaded, loading)}
    today={view.today}
    sentence={detailSentence({ listens, seconds, rank })}
    note={durationNote(listens, seconds, detail.unknown_duration_listens)}
    {...ridge}
    {loading}
    first={detail.first_listen}
    last={detail.last_listen}
    tz={view.tz}
    tags={detail.tags?.length ? tags : undefined}
  />

  {#if listens > 0}
    <div class="page-body">
      <div class="tops">
        <RankList title="Top tracks" items={tracks} platforms />
        {#if loaded.albums.length > 0}
          <section>
            <SectionHead title="Top albums" />
            <div class="albums">
              {#if albums.featured}
                <FeaturedAlbum album={albums.featured} rank={albums.rank} {base} />
              {/if}
              {#if albums.rest.length > 0}
                <div class="rest"><RankList items={albums.rest} max={albums.max} platforms /></div>
              {/if}
            </div>
          </section>
        {/if}
      </div>
      {#if hours?.some(Boolean) && weekdays?.some(Boolean)}
        <Rhythm {hours} days={weekdays} tz={view.tz} />
      {/if}
      <RecentStrip items={recent} {base} href={historyHref(base, { artist })} now={$ticking} />
    </div>
  {/if}
{/if}

<style>
  .tops {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr));
    gap: 44px;
  }
  .tops > section {
    min-width: 0;
  }
  .albums {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 14px 24px;
  }
  .rest {
    flex: 1 1 260px;
    min-width: 0;
  }

  .msg {
    max-width: 1180px;
    margin: 0 auto;
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
