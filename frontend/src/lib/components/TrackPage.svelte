<script lang="ts">
  import { detailSentence } from '#lib/detailHead.ts';
  import { detailPage } from '#lib/detailPage.svelte.ts';
  import { formatCount } from '#lib/format.ts';
  import { albumHref, artistHref } from '#lib/links.ts';
  import { durationNote } from '#lib/overview.ts';
  import DetailHead from './DetailHead.svelte';
  import RecentStrip from './RecentStrip.svelte';
  import Rhythm from './Rhythm.svelte';
  import SectionHead from './SectionHead.svelte';

  let { token }: { token?: string } = $props();

  const RECENT = 20;

  const page = detailPage(() => token, ['artist', 'track'], async (client, filter) => {
    const [detail, recent] = await Promise.all([
      client.track(filter.artist, filter.track, filter),
      client.recent(RECENT, filter)
    ]);
    return { detail, recent };
  });
  const { base, loaded } = $derived(page);

  const lengthText = (sec: number) => `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, '0')}`;
</script>

{#if page.message}
  <p class="page-message">{page.message}</p>
{:else if loaded}
  {@const { detail, recent } = loaded}
  {@const { artist, track, album, albums = [], listens, seconds, hours, weekdays } = detail}
  <!-- The API counts all time when no play in the range names an album; a recent play that does rules that out. -->
  {@const inRange = recent.some((p) => p.album != null)}

  {#snippet facts()}
    <a href={artistHref(base, artist)}>{artist}</a>{#if album}{' · '}<a href={albumHref(base, artist, album)}>{album}</a>{/if}{#if detail.duration_sec}{` · ${lengthText(detail.duration_sec)}`}{/if}{#if detail.loved}{' · '}<span class="loved">Loved</span>{/if}
  {/snippet}

  <DetailHead
    kind="track"
    name={track}
    image={detail.image_url}
    query={`${artist} ${track}`}
    match={{ type: 'track', artist, title: track, album: album ?? undefined }}
    sentence={detailSentence({ listens, seconds })}
    note={durationNote(listens, seconds, detail.unknown_duration_listens)}
    first={detail.first_listen}
    last={detail.last_listen}
    {...page.head}
    {facts}
  />

  {#if listens > 0 || albums.length > 1}
    <div class="page-body">
      {#if albums.length > 1}
        <section>
          <SectionHead title="Appears on" />
          <ul>
            {#each albums as a (a.album)}
              <li>
                <a href={albumHref(base, artist, a.album)}>{a.album}</a>
                {#if inRange}<span class="count">{formatCount(a.listens)}</span>{/if}
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      {#if hours?.some(Boolean) && weekdays?.some(Boolean)}
        <Rhythm {hours} days={weekdays} tz={page.tz} />
      {/if}
      <RecentStrip items={recent} {base} limit={RECENT} tz={page.tz} today={page.today} />
    </div>
  {/if}
{/if}

<style>
  .loved {
    color: var(--accent-text);
    font-weight: 600;
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 7px;
    max-width: 640px;
    margin: 0;
    padding: 0;
    font-size: 14px;
    list-style: none;
  }
  li {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 16px;
  }
  li a {
    min-width: 0;
    color: var(--text);
    overflow-wrap: anywhere;
    text-decoration: none;
  }
  li a:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .count {
    color: var(--text-muted);
    font-size: 12.5px;
    font-variant-numeric: tabular-nums;
  }
</style>
