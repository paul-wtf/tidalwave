<script lang="ts">
  import { detailSentence } from '#lib/detailHead.ts';
  import { detailPage } from '#lib/detailPage.svelte.ts';
  import { artistHref } from '#lib/links.ts';
  import { trackTitleItems } from '#lib/listItems.ts';
  import { durationNote } from '#lib/overview.ts';
  import AlbumRuns from './AlbumRuns.svelte';
  import DetailHead from './DetailHead.svelte';
  import RankList from './RankList.svelte';
  import Rhythm from './Rhythm.svelte';

  let { token }: { token?: string } = $props();

  const page = detailPage(() => token, ['artist', 'album'], async (client, filter) => {
    const [detail, tracks, runs] = await Promise.all([
      client.album(filter.artist, filter.album, filter),
      client.topTracks(100, filter),
      client.albumRuns(5, filter)
    ]);
    return { detail, tracks, runs };
  });
  const { base, loaded } = $derived(page);
</script>

{#if page.message}
  <p class="page-message">{page.message}</p>
{:else if loaded}
  {@const { detail, tracks, runs } = loaded}
  {@const { artist, album, year, listens, seconds, hours, weekdays } = detail}
  {@const count = detail.track_count}

  {#snippet facts()}
    <a href={artistHref(base, artist)}>{artist}</a>{#if year != null}{` · ${year}`}{/if}{#if count != null}{` · ${count} track${count === 1 ? '' : 's'}`}{/if}
  {/snippet}

  <DetailHead
    kind="album"
    name={album}
    image={detail.image_url}
    query={`${artist} ${album}`}
    match={{ type: 'album', artist, title: album }}
    sentence={detailSentence({ listens, seconds })}
    note={durationNote(listens, seconds, detail.unknown_duration_listens)}
    first={detail.first_listen}
    last={detail.last_listen}
    {...page.head}
    {facts}
  />

  {#if listens > 0}
    <div class="page-body">
      {#if hours?.some(Boolean) && weekdays?.some(Boolean)}
        <Rhythm {hours} days={weekdays} tz={page.tz} />
      {/if}
      {#if runs.total > 0}<AlbumRuns {runs} {base} tz={page.tz} single card={false} />{/if}
      <RankList title="Tracks" items={trackTitleItems(tracks, base)} platforms />
    </div>
  {/if}
{/if}
