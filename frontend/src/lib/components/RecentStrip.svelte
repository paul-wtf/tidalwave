<script lang="ts">
  import type { RecentItem } from '#lib/api/client.ts';
  import { localDate } from '#lib/days.ts';
  import { formatLongDate, formatRelative, formatTime } from '#lib/format.ts';
  import { trackHref } from '#lib/links.ts';
  import Cover from './Cover.svelte';
  import SectionHead from './SectionHead.svelte';

  let { items, base = '', href, now = new Date(), limit = 12, tz, today = localDate(now, tz ?? 'UTC') }: {
    items: RecentItem[];
    base?: string;
    href?: string;
    now?: Date;
    limit?: number;
    /** When given, the tiles show date and time instead of "3 days ago"; null for a share. */
    tz?: string | null;
    /** With `tz`: the current day there, whose year is left out. */
    today?: string;
  } = $props();

  const visible = $derived(items.slice(0, limit));

  function when(playedAt: string): string {
    if (tz === undefined) return formatRelative(playedAt, now);
    const day = formatLongDate(playedAt, tz).replace(` ${today.slice(0, 4)}`, '');
    return `${day}, ${formatTime(playedAt, tz)}`;
  }
</script>

{#if visible.length > 0}
  <section>
    <SectionHead title="Recent" {href} />
    <ul>
      {#each visible as item, i (item.id ?? `${i}`)}
        {@const time = when(item.played_at)}
        <li>
          <a
            href={trackHref(base, item.artist, item.track)}
            title="{item.track} — {item.artist}"
            aria-label="{item.track} by {item.artist}, {time}"
          >
            <Cover src={item.image_url} alt="" size={92} />
            <b>{item.track}</b>
            <time datetime={item.played_at}>{time}</time>
          </a>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  section {
    container-type: inline-size;
    min-width: 0;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 8px;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  @container (min-width: 880px) {
    ul {
      grid-template-columns: repeat(12, minmax(0, 1fr));
    }
  }
  li {
    min-width: 0;
  }
  li a {
    display: block;
    color: var(--text-dim);
    font-size: 10.5px;
    line-height: 1.3;
    text-decoration: none;
  }
  li a :global(img),
  li a :global(.placeholder) {
    width: 100% !important;
    height: auto !important;
    aspect-ratio: 1;
    margin-bottom: 6px;
  }
  b {
    display: block;
    overflow: hidden;
    /* room for the hover underline, which the ellipsis box would clip */
    margin-bottom: -2px;
    padding-bottom: 2px;
    color: var(--text);
    font-size: 11px;
    font-weight: 500;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  li a:hover b {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  time {
    display: block;
  }
  @media (max-width: 899px) {
    ul {
      display: flex;
      overflow-x: auto;
      scrollbar-width: none;
      /* room for the focus outline, which the scrolling box would clip */
      margin: -4px;
      padding: 4px;
      scroll-padding: 4px;
    }
    li {
      flex: 0 0 92px;
    }
  }
</style>
