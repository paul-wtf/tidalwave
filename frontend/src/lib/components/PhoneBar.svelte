<script lang="ts">
  import Brand from './Brand.svelte';

  let {
    label, open, searching, onsearch, onsections,
    searchButton = $bindable(), sectionButton = $bindable()
  }: {
    label: string;
    open: boolean;
    searching: boolean;
    onsearch: () => void;
    onsections: () => void;
    searchButton?: HTMLButtonElement;
    sectionButton?: HTMLButtonElement;
  } = $props();
</script>

<header class="phone-bar">
  <Brand small />
  <button
    type="button"
    class="search"
    data-opens="navigation"
    aria-haspopup="dialog"
    aria-expanded={open && searching}
    bind:this={searchButton}
    onclick={onsearch}
  >
    Search
  </button>
  <button
    type="button"
    class="section"
    data-opens="navigation"
    aria-haspopup="dialog"
    aria-expanded={open}
    bind:this={sectionButton}
    onclick={onsections}
  >
    {label}
  </button>
</header>

<style>
  .phone-bar {
    position: fixed;
    inset: 0 0 auto;
    z-index: 61;
    display: flex;
    align-items: center;
    gap: 8px;
    height: var(--bar-h);
    padding: 0 12px 0 16px;
    background: var(--mantle);
  }
  button {
    height: 36px;
    padding: 0 11px;
    border: 0;
    border-radius: var(--r-xs);
    background: var(--surface0);
    color: var(--text);
    font-family: inherit;
    font-size: 12.5px;
    white-space: nowrap;
    cursor: pointer;
  }
  .search {
    margin-left: auto;
    color: var(--text-muted);
  }
  .section[aria-expanded='true'] {
    background: var(--accent-text);
    color: var(--accent-contrast);
    font-weight: 700;
  }
</style>
