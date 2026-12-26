<script lang="ts">
  import { formatCount } from '#lib/format.ts';
  import type { ListItem } from '#lib/listItems.ts';
  import Cover from './Cover.svelte';
  import PlatformLinks from './PlatformLinks.svelte';
  import SectionHead from './SectionHead.svelte';
  import ShowAll from './ShowAll.svelte';

  let {
    title, items, href, cover = 30, formatValue = formatCount, limit = Infinity, max, platforms = false
  }: {
    title?: string;
    items: ListItem[];
    href?: string;
    cover?: number;
    formatValue?: (n: number) => string;
    limit?: number;
    max?: number;
    platforms?: boolean;
  } = $props();

  const top = $derived(max ?? Math.max(0, ...items.map((item) => item.count)));
  const share = (count: number) => (top > 0 ? Math.min(count / top, 1) * 100 : 0);

  // Holds the list that was opened, so that new data starts short again.
  let opened = $state.raw<ListItem[]>();
  const expanded = $derived(opened === items);

  /** Up to here a name beside six links would keep less than about 175 px. */
  const NARROW = 500;
  let width = $state(0);
  const narrow = $derived(width > 0 && width <= NARROW);
  /** Wider than any column of Overview, whose bars stay small. */
  const WIDE = 700;

  const hoverable = window.matchMedia?.('(hover: hover)').matches;
  let hovered = $state<number | null>(null);
  let focused = $state<number | null>(null);

  function leaveFocus(e: FocusEvent & { currentTarget: HTMLElement }, i: number) {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null) && focused === i) focused = null;
  }
</script>

<section bind:clientWidth={width}>
  {#if title}<SectionHead {title} {href} />{/if}
  {#if items.length === 0}
    <p class="empty">No data yet.</p>
  {:else}
    <ol class:narrow={platforms && narrow} class:wide={width > WIDE}>
      {#each expanded ? items : items.slice(0, limit) as item, i}
        {@const always = narrow || !hoverable || !item.href}
        {@const linked = platforms && item.query && (always || hovered === i || focused === i)}
        <li
          class:two-lines={linked && narrow}
          onpointerenter={() => (hovered = i)}
          onpointerleave={() => hovered === i && (hovered = null)}
          onfocusin={() => (focused = i)}
          onfocusout={(e) => leaveFocus(e, i)}
        >
          <span class="rank">{item.rank ?? i + 1}</span>
          <Cover src={item.image} alt="" size={cover} />
          <span class="what">
            {#if item.href}
              <a class="name" href={item.href} title={item.label}>{item.label}</a>
            {:else}
              <span class="name" title={item.label}>{item.label}</span>
            {/if}
            {#if linked && item.query}
              <span class="links"><PlatformLinks query={item.query} /></span>
            {/if}
          </span>
          <span class="bar" aria-hidden="true"><span class="fill" style="width: {share(item.count)}%"></span></span>
          <span class="count">{formatValue(item.count)}</span>
        </li>
      {/each}
    </ol>
    {#if items.length > limit}
      <ShowAll total={items.length} {expanded} onclick={() => (opened = expanded ? undefined : items)} />
    {/if}
  {/if}
</section>

<style>
  section {
    min-width: 0;
  }
  ol {
    display: grid;
    /* the bar gives way to the name in a narrow column */
    grid-template-columns: 2ch auto minmax(0, 1fr) clamp(32px, var(--bar, 18%), 64px) auto;
    column-gap: 11px;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .wide {
    grid-template-columns: 2ch auto minmax(0, 1fr) 30% auto;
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
  .what {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--text);
    text-decoration: none;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .narrow {
    /* leaves a name 13 characters per line at 320 px */
    --bar: 12%;
  }
  .narrow .name {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    line-height: 1.3;
    overflow-wrap: anywhere;
    white-space: normal;
  }
  .name:any-link:hover {
    color: var(--accent-text);
  }
  .links {
    display: inline-flex;
    animation: links-in var(--dur-fast) var(--ease-out);
  }
  @keyframes links-in {
    from {
      opacity: 0;
    }
  }
  .two-lines {
    row-gap: 3px;
  }
  .two-lines .what {
    display: contents;
  }
  .two-lines .name {
    grid-area: 1 / 3;
  }
  .two-lines .bar {
    grid-area: 1 / 4;
  }
  .two-lines .count {
    grid-area: 1 / 5;
  }
  .two-lines .links {
    grid-area: 2 / 3 / auto / -1;
  }
  .two-lines .rank {
    grid-area: 1 / 1 / span 2;
  }
  .two-lines > :global(:is(img, .placeholder)) {
    grid-area: 1 / 2 / span 2;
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
