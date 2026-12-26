<script lang="ts">
  import { detailSentence } from '#lib/detailHead.ts';
  import { detailPage } from '#lib/detailPage.svelte.ts';
  import { genreHref, historyHref } from '#lib/links.ts';
  import { albumItems, isNamed, trackTitleItems } from '#lib/listItems.ts';
  import { durationNote } from '#lib/overview.ts';
  import { ticking } from '#lib/stores/now.ts';
  import DetailHead from './DetailHead.svelte';
  import FeaturedAlbum from './FeaturedAlbum.svelte';
  import RankList from './RankList.svelte';
  import RecentStrip from './RecentStrip.svelte';
  import Rhythm from './Rhythm.svelte';
  import SectionHead from './SectionHead.svelte';

  let { token }: { token?: string } = $props();

  const page = detailPage(() => token, ['artist'], async (client, filter) => {
    const [detail, tracks, albums, recent] = await Promise.all([
      client.artist(filter.artist, filter),
      client.topTracks(10, filter),
      client.topAlbums(10, filter),
      client.recent(12, filter)
    ]);
    return { detail, tracks, albums, recent };
  });
  const { base, loaded } = $derived(page);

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

{#if page.message}
  <p class="page-message">{page.message}</p>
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
    sentence={detailSentence({ listens, seconds, rank })}
    note={durationNote(listens, seconds, detail.unknown_duration_listens)}
    first={detail.first_listen}
    last={detail.last_listen}
    {...page.head}
    tags={detail.tags?.length ? tags : undefined}
  />

  {#if listens > 0}
    <div class="page-body">
      <div class="tops">
        <RankList title="Top tracks" items={trackTitleItems(loaded.tracks, base)} platforms />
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
        <Rhythm {hours} days={weekdays} tz={page.tz} />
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
</style>
