<script lang="ts">
  import type { Snippet } from 'svelte';
  import { statsApi, type ScopeInfo } from '#lib/api/client.ts';
  import { sharedRange } from '#lib/stores/sharedRange.ts';
  import Header from '#lib/components/Header.svelte';
  import Nav from '#lib/components/Nav.svelte';
  import Search from '#lib/components/Search.svelte';

  let { data, children }: { data: { token: string }; children?: Snippet } = $props();

  let latestYear = $state<number | null>(null);
  let scopeInfo = $state<ScopeInfo | null>(null);
  let editing = $state(false);
  let from = $state('');
  let to = $state('');

  const minDay = $derived(scopeInfo?.floor ? scopeInfo.floor.slice(0, 10) : undefined);
  const maxDay = $derived(scopeInfo?.ceiling ? scopeInfo.ceiling.slice(0, 10) : undefined);

  $effect(() => {
    latestYear = null;
    scopeInfo = null;
    sharedRange.set(null);
    editing = false;
    const client = statsApi(data.token);
    client
      .years()
      .then((years) => (latestYear = years[0]?.year ?? null))
      .catch(() => (latestYear = null));
    client
      .scope()
      .then((info) => (scopeInfo = info))
      .catch(() => (scopeInfo = null));
  });

  function openRange() {
    from = $sharedRange?.from ?? minDay ?? '';
    to = $sharedRange?.to ?? maxDay ?? '';
    editing = !editing;
  }

  function applyRange() {
    if (!from || !to || from > to) return;
    const clampedFrom = minDay && from < minDay ? minDay : from;
    const clampedTo = maxDay && to > maxDay ? maxDay : to;
    if (clampedFrom > clampedTo) return;
    sharedRange.set({ from: clampedFrom, to: clampedTo });
    editing = false;
  }

  function resetRange() {
    sharedRange.set(null);
    editing = false;
  }

  const links = $derived([
    { href: `/s/${data.token}`, label: 'Overview' },
    { href: `/s/${data.token}/artists`, label: 'Artists' },
    { href: `/s/${data.token}/tracks`, label: 'Tracks' },
    { href: `/s/${data.token}/albums`, label: 'Albums' },
    { href: `/s/${data.token}/insights`, label: 'Insights' },
    { href: `/s/${data.token}/history`, label: 'History' },
    ...(latestYear != null
      ? [{ href: `/s/${data.token}/year/${latestYear}`, label: String(latestYear), section: true }]
      : [])
  ]);
</script>

<Header>
  {#snippet nav()}<Nav {links} />{/snippet}
  <div class="share-range">
    <button type="button" class="range-btn" onclick={openRange} aria-expanded={editing}>
      {$sharedRange ? `${$sharedRange.from} – ${$sharedRange.to}` : 'Filter range'}
    </button>
    {#if editing}
      <div class="panel" role="group" aria-label="Narrow shared range">
        <label>
          <span>From</span>
          <input type="date" bind:value={from} min={minDay} max={to || maxDay} />
        </label>
        <label>
          <span>To</span>
          <input type="date" bind:value={to} min={from || minDay} max={maxDay} />
        </label>
        <div class="actions">
          {#if $sharedRange}
            <button type="button" class="ghost" onclick={resetRange}>Reset</button>
          {/if}
          <button type="button" disabled={!from || !to || from > to} onclick={applyRange}>Apply</button>
        </div>
      </div>
    {/if}
  </div>
  <Search token={data.token} />
</Header>

{@render children?.()}

<style>
  .share-range {
    position: relative;
    display: inline-flex;
    align-items: center;
  }
  .range-btn,
  input,
  .actions button {
    font-family: var(--font-mono);
    font-size: 0.72rem;
    padding: 0.32rem 0.6rem;
    border-radius: var(--r-xs);
    border: 1px solid var(--surface0);
    background: var(--surface0);
    color: var(--text);
    cursor: pointer;
  }
  .panel {
    position: fixed;
    top: var(--bar-h);
    right: clamp(1rem, 4vw, 2rem);
    z-index: 15;
    background: var(--base);
    border: 1px solid var(--surface0);
    border-radius: var(--r-md);
    padding: 0.8rem;
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
    box-shadow: var(--glass-shadow);
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    font-size: 0.72rem;
    color: var(--text-muted);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.4rem;
  }
  .ghost {
    background: transparent;
    color: var(--text-muted);
  }
</style>
