<script lang="ts">
  import type { Genres, SortBy } from '#lib/api/client.ts';
  import { formatCount, formatDuration } from '#lib/format.ts';
  import { genreHref } from '#lib/links.ts';
  import SectionHead from './SectionHead.svelte';

  let {
    genres,
    base = '',
    sort = 'listens',
    onSortChange,
    card = true
  }: {
    genres: Genres;
    base?: string;
    sort?: SortBy;
    onSortChange?: (s: SortBy) => void;
    card?: boolean;
  } = $props();

  const val = (g: Genres['genres'][number]) => (sort === 'time' ? (g.seconds ?? 0) : g.listens);
  const top = $derived(genres.genres.slice(0, 10));
  const max = $derived(Math.max(1, ...top.map(val)));
  const pending = $derived(genres.tagged_artists < genres.artists);
</script>

{#snippet sorting()}
  {#if onSortChange}
    <div class="sort" role="group" aria-label="Sort genres by">
      {#each ['listens', 'time'] as const as s (s)}
        <button type="button" aria-pressed={sort === s} onclick={() => onSortChange?.(s)}>
          {s === 'listens' ? 'Listens' : 'Time'}
        </button>
      {/each}
    </div>
  {/if}
{/snippet}

<section class:glass={card}>
  {#if card}
    <div class="head">
      <h2>Genres</h2>
      {@render sorting()}
    </div>
  {:else}
    <SectionHead title="Genres" level={3}>{@render sorting()}</SectionHead>
  {/if}
  {#if genres.artists === 0}
    <p class="empty">No data yet.</p>
  {:else if genres.tagged_artists === 0}
    <p class="note" role="status">Genres are still being looked up, a few artists every few minutes.</p>
  {:else}
    {#if pending}
      <p class="note" role="status">
        Tags for {formatCount(genres.tagged_artists)} of {formatCount(genres.artists)} artists so far.
        The ranking changes as the rest arrive.
      </p>
    {/if}
    {#if top.length === 0}
      {#if !pending}<p class="empty">No genres are known for these artists yet.</p>{/if}
    {:else}
      <ol>
        {#each top as g (g.genre)}
          <li title="{formatCount(g.artists)} {g.artists === 1 ? 'artist' : 'artists'}">
            <a class="name" href={genreHref(base, g.genre)}>{g.genre}</a>
            <span class="track" aria-hidden="true">
              <span class="fill" style="width: {(val(g) / max) * 100}%"></span>
            </span>
            <span class="count">{sort === 'time' ? formatDuration(val(g)) : formatCount(val(g))}</span>
          </li>
        {/each}
      </ol>
    {/if}
  {/if}
</section>

<style>
  section.glass {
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
  .sort {
    display: flex;
    gap: 0.25rem;
  }
  .sort button {
    border: 0;
    border-radius: var(--r-xs);
    padding: 0.22rem 0.55rem;
    background: transparent;
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 0.72rem;
    cursor: pointer;
  }
  .sort button:hover {
    color: var(--text);
  }
  .sort button[aria-pressed='true'] {
    background: var(--surface0);
    color: var(--text);
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: minmax(5rem, max-content) minmax(0, 1fr) max-content;
    column-gap: 0.9rem;
    row-gap: 0.55rem;
    align-items: center;
  }
  li {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: center;
  }
  .name {
    color: var(--text);
    text-decoration: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 14rem;
    transition: color var(--dur-fast) var(--ease-out);
  }
  .name:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .track {
    display: block;
    height: 0.8rem;
  }
  .fill {
    display: block;
    height: 100%;
    min-width: 2px;
    border-radius: 0 var(--r-xs) var(--r-xs) 0;
    background: var(--accent);
    transition: width var(--dur) var(--ease-out);
  }
  .count {
    font-family: var(--font-mono);
    font-size: 0.85rem;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
    text-align: right;
  }
  .note {
    margin: 0 0 1rem;
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
</style>
