<script lang="ts">
  import type { Snippet } from 'svelte';

  let { title, href, level = 2, id, note, children }: {
    title: string;
    href?: string;
    level?: 2 | 3;
    id?: string;
    note?: string;
    children?: Snippet;
  } = $props();
</script>

<div class="head">
  <svelte:element this={`h${level}`} {id} class="title">{title}</svelte:element>
  {#if href}<a {href}>View all →</a>{/if}
  {@render children?.()}
  {#if note}<small>{note}</small>{/if}
</div>

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem 1rem;
    margin-bottom: 14px;
  }
  .head:has(small) {
    row-gap: 0;
  }
  .title {
    min-width: 0;
    font-size: 19px;
    letter-spacing: -0.02em;
  }
  small {
    flex: 1 0 100%;
    color: var(--text-dim);
    font-size: 11px;
  }
  a {
    color: var(--text-dim);
    font-size: 11px;
    text-decoration: none;
    white-space: nowrap;
  }
  a:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
</style>
