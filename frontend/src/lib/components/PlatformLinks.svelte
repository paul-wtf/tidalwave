<script lang="ts">
  import {
    LINKHOP_BRAND,
    PLATFORMS,
    linkhopMatch,
    linkhopSearch,
    type LinkhopMatchTarget
  } from '#lib/platforms.ts';
  import { config } from '#lib/stores/config.ts';
  import PlatformIcon from './PlatformIcon.svelte';

  let { query, match }: { query: string; match?: LinkhopMatchTarget } = $props();

  const linkhopHref = $derived(
    $config.linkhopUrl
      ? match
        ? linkhopMatch($config.linkhopUrl, match)
        : linkhopSearch($config.linkhopUrl, query)
      : null
  );
</script>

<span class="platforms">
  {#each PLATFORMS as p (p.id)}
    <a
      class="platform"
      style="--brand: {p.brand}"
      href={p.search(query)}
      target="_blank"
      rel="noopener noreferrer"
      title="Open on {p.name}"
      aria-label="Open “{query}” on {p.name}"
      onclick={(e) => e.stopPropagation()}
    >
      <PlatformIcon id={p.id} />
    </a>
  {/each}
  {#if linkhopHref}
    <a
      class="platform"
      style="--brand: {LINKHOP_BRAND}"
      href={linkhopHref}
      target="_blank"
      rel="noopener noreferrer"
      title="Find on every service with linkhop"
      aria-label="Find “{query}” on every service with linkhop"
      onclick={(e) => e.stopPropagation()}
    >
      <PlatformIcon id="linkhop" />
    </a>
  {/if}
</span>

<style>
  .platforms {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
  }
  .platform {
    width: 1rem;
    height: 1rem;
    color: var(--text-dim);
    transition: color var(--dur-fast) var(--ease-out), transform var(--dur-fast) var(--ease-out);
  }
  .platform:hover,
  .platform:focus-visible {
    color: var(--brand);
    transform: translateY(-1px);
    outline: none;
  }
</style>
