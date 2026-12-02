<script lang="ts">
  import PlatformLinks from './PlatformLinks.svelte';
  import Cover from './Cover.svelte';
  import type { Snippet } from 'svelte';

  type Item = { label: string; count: number; query?: string; href?: string; image?: string | null };
  let {
    title,
    items,
    initial = 5,
    href,
    covers = false,
    formatValue = (n: number) => String(n),
    actions
  }: {
    title: string;
    items: Item[];
    initial?: number;
    href?: string;
    covers?: boolean;
    formatValue?: (n: number) => string;
    actions?: Snippet;
  } = $props();
  const max = $derived(items.reduce((m, i) => Math.max(m, i.count), 0) || 1);

  let expanded = $state(false);
  const visible = $derived(expanded ? items : items.slice(0, initial));

  const hoverable = typeof window !== 'undefined' && window.matchMedia?.('(hover: hover)').matches;
  let hovered = $state<number | null>(null);
  let focused = $state<number | null>(null);
  const showLinks = (item: Item, i: number) =>
    !hoverable || !item.href || hovered === i || focused === i;

  function leaveFocus(e: FocusEvent, i: number) {
    const li = e.currentTarget as HTMLElement;
    if (!li.contains(e.relatedTarget as Node | null) && focused === i) focused = null;
  }
</script>

<section class="glass">
  <div class="head">
    <h2>{title}</h2>
    {#if href}<a class="all" {href}>View all →</a>{/if}
    {@render actions?.()}
  </div>
  {#if items.length === 0}
    <p class="empty">No data yet.</p>
  {:else}
    <ol>
      {#each visible as item, i}
        <li
          onpointerenter={() => (hovered = i)}
          onpointerleave={() => hovered === i && (hovered = null)}
          onfocusin={() => (focused = i)}
          onfocusout={(e) => leaveFocus(e, i)}
        >
          <span class="bar" class:top={i === 0} style="width: {(item.count / max) * 100}%"></span>
          <span class="rank">{i + 1}</span>
          {#if covers}<span class="cover"><Cover src={item.image} alt="" size={32} /></span>{/if}
          <span class="label">
            {#if item.href}<a href={item.href}>{item.label}</a>{:else}{item.label}{/if}
          </span>
          {#if item.query && showLinks(item, i)}
            <span class="links"><PlatformLinks query={item.query} /></span>
          {/if}
          <span class="count">{formatValue(item.count)}</span>
        </li>
      {/each}
    </ol>
    {#if !href && items.length > initial}
      <button class="more" onclick={() => (expanded = !expanded)}>
        {expanded ? 'Show less' : `Show ${items.length - initial} more`}
      </button>
    {/if}
  {/if}
</section>

<style>
  section {
    padding: 1.4rem 1.5rem;
  }
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 1rem;
    margin: 0 0 1rem;
  }
  h2 {
    font-size: 1.35rem;
    color: var(--text);
    margin: 0;
  }
  .all {
    font-family: var(--font-mono);
    font-size: 0.72rem;
    color: var(--text-muted);
    text-decoration: none;
    white-space: nowrap;
    transition: color var(--dur-fast) var(--ease-out);
  }
  .all:hover {
    color: var(--accent-text);
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
  }
  li {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.45rem 0.6rem;
    border-radius: var(--r-sm);
    overflow: hidden;
  }
  .bar {
    position: absolute;
    inset: 0;
    background: var(--accent);
    opacity: 0.12;
    z-index: 0;
    border-radius: var(--r-sm);
    transition: width var(--dur) var(--ease-out);
  }
  .bar.top {
    opacity: 0.22;
  }
  .rank {
    z-index: 1;
    font-family: var(--font-mono);
    font-size: 0.72rem;
    color: var(--text-dim);
    min-width: 1.2rem;
  }
  .cover {
    z-index: 1;
    display: flex;
  }
  .label {
    z-index: 1;
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .label a {
    color: inherit;
    text-decoration: none;
  }
  .label a:hover {
    color: var(--accent-text);
  }
  .links {
    z-index: 1;
    display: inline-flex;
    animation: links-in var(--dur-fast) var(--ease-out);
  }
  @keyframes links-in {
    from {
      opacity: 0;
    }
  }
  .count {
    z-index: 1;
    font-family: var(--font-mono);
    font-size: 0.85rem;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
  .more {
    margin-top: 0.6rem;
    width: 100%;
    background: none;
    border: 0;
    padding: 0.6rem 0 0.1rem;
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 0.72rem;
    text-transform: lowercase;
    text-align: left;
    cursor: pointer;
    transition: color var(--dur-fast) var(--ease-out);
  }
  .more:hover {
    color: var(--accent-text);
  }
</style>
