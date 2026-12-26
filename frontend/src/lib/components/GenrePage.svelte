<script lang="ts">
  import { detailSentence } from '#lib/detailHead.ts';
  import { detailPage } from '#lib/detailPage.svelte.ts';
  import { artistItems } from '#lib/listItems.ts';
  import { durationNote } from '#lib/overview.ts';
  import DetailHead from './DetailHead.svelte';
  import RankList from './RankList.svelte';

  let { token }: { token?: string } = $props();

  const page = detailPage(() => token, ['genre'], async (client, filter) => {
    const [detail, top] = await Promise.all([
      client.genre(filter.genre, filter),
      client.topArtists(100, filter)
    ]);
    return { detail, top };
  });
  const { base, loaded } = $derived(page);
</script>

{#if page.message}
  <p class="page-message">{page.message}</p>
{:else if loaded}
  {@const { genre, listens, seconds, artists, unknown_duration_listens: unknown } = loaded.detail}

  <DetailHead
    kind="genre"
    name={genre}
    sentence={detailSentence({ listens, seconds, artists })}
    note={durationNote(listens, seconds, unknown)}
    {...page.head}
  />

  {#if listens > 0}
    <div class="page-body">
      <RankList title="Top artists" items={artistItems(loaded.top, base)} cover={44} platforms />
    </div>
  {/if}
{/if}
