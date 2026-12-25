<script lang="ts">
  import { formatCount } from '#lib/format.ts';
  import type { ListItem } from '#lib/listItems.ts';
  import Cover from './Cover.svelte';
  import SectionHead from './SectionHead.svelte';

  let { title, items, href, cover = 30 }:
    { title: string; items: ListItem[]; href?: string; cover?: number } = $props();

  const max = $derived(items[0]?.count ?? 0);
  const share = (count: number) => (max > 0 ? Math.min(count / max, 1) * 100 : 0);
</script>

<section>
  <SectionHead {title} {href} />
  {#if items.length === 0}
    <p class="empty">No data yet.</p>
  {:else}
    <ol>
      {#each items as item, i}
        <li>
          <span class="rank">{i + 1}</span>
          <Cover src={item.image} alt="" size={cover} />
          {#if item.href}
            <a class="name" href={item.href} title={item.label}>{item.label}</a>
          {:else}
            <span class="name" title={item.label}>{item.label}</span>
          {/if}
          <span class="bar" aria-hidden="true"><span class="fill" style="width: {share(item.count)}%"></span></span>
          <span class="count">{formatCount(item.count)}</span>
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  section {
    min-width: 0;
  }
  ol {
    display: grid;
    /* the bar gives way to the name in a narrow column */
    grid-template-columns: 2ch auto minmax(0, 1fr) clamp(32px, 18%, 64px) auto;
    column-gap: 11px;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: center;
    padding: 5px 0;
    font-size: 14px;
  }
  .rank {
    color: var(--text-dim);
    font-size: 11px;
  }
  .name {
    overflow: hidden;
    color: var(--text);
    text-decoration: none;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  a:hover {
    color: var(--accent-text);
  }
  .bar {
    height: 4px;
    background: var(--surface0);
  }
  .fill {
    display: block;
    height: 100%;
    background: var(--accent);
  }
  .count {
    min-width: 30px;
    color: var(--text-muted);
    font-size: 12.5px;
    font-variant-numeric: tabular-nums;
    text-align: right;
  }
  .empty {
    margin: 0;
    color: var(--text-dim);
  }
</style>
