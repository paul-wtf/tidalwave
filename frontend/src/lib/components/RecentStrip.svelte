<script lang="ts">
  import type { RecentItem } from '#lib/api/client.ts';
  import { formatRelative } from '#lib/format.ts';
  import { trackHref } from '#lib/links.ts';
  import Cover from './Cover.svelte';

  let { items, base = '', href, now = new Date() }:
    { items: RecentItem[]; base?: string; href?: string; now?: Date } = $props();

  const visible = $derived(items.slice(0, 12));
</script>

{#if visible.length > 0}
  <section>
    <div class="head">
      <h2>Recent</h2>
      {#if href}<a class="all" {href}>View all →</a>{/if}
    </div>
    <ul>
      {#each visible as item, i (item.id ?? `${i}`)}
        {@const ago = formatRelative(item.played_at, now)}
        <li>
          <a
            href={trackHref(base, item.artist, item.track)}
            title="{item.track} — {item.artist}"
            aria-label="{item.track} by {item.artist}, {ago}"
          >
            <Cover src={item.image_url} alt="" size={92} />
            <b>{item.track}</b>
            <time datetime={item.played_at}>{ago}</time>
          </a>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  section {
    min-width: 0;
  }
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 14px;
  }
  h2 {
    font-size: 19px;
    letter-spacing: -0.02em;
  }
  .all {
    color: var(--text-dim);
    font-size: 11px;
    text-decoration: none;
    white-space: nowrap;
  }
  .all:hover {
    color: var(--accent-text);
  }
  ul {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    gap: 8px;
    list-style: none;
    margin: 0;
    padding: 0;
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
    color: var(--text);
    font-size: 11px;
    font-weight: 500;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  li a:hover b {
    color: var(--accent-text);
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
