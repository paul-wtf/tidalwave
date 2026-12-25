<script lang="ts">
  import { untrack } from 'svelte';
  import { clampSpan, type Span } from '#lib/days.ts';
  import { CALENDAR, range, type RangeSel } from '#lib/stores/range.ts';
  import { sharedRange } from '#lib/stores/sharedRange.ts';

  let { mode, bounds, onclose }: { mode: 'own' | 'shared'; bounds?: Span; onclose: () => void } = $props();

  const DAY: RangeSel = { kind: 'rolling', key: '24h' };

  const initial = untrack(() =>
    mode === 'shared' ? $sharedRange ?? bounds : $range.kind === 'custom' ? $range : undefined
  );
  let from = $state(initial?.from ?? '');
  let to = $state(initial?.to ?? '');

  const valid = $derived(
    from !== '' && to !== '' && from <= to && (!bounds || (from <= bounds.to && to >= bounds.from))
  );

  function isActive(sel: RangeSel): boolean {
    return sel.kind !== 'custom' && $range.kind === sel.kind && $range.key === sel.key;
  }

  function choose(sel: RangeSel) {
    range.set(sel);
    onclose();
  }

  function apply() {
    if (!valid) return;
    const dates = bounds ? clampSpan({ from, to }, bounds) : { from, to };
    if (mode === 'shared') sharedRange.set(dates);
    else range.set({ kind: 'custom', ...dates });
    onclose();
  }

  function reset() {
    sharedRange.set(null);
    onclose();
  }
</script>

{#snippet option(label: string, sel: RangeSel)}
  <button type="button" aria-pressed={isActive(sel)} onclick={() => choose(sel)}>{label}</button>
{/snippet}

{#if mode === 'own'}
  <div class="options">
    {@render option('Last 24 hours', DAY)}
    {#each CALENDAR as { key, label } (key)}
      {@render option(label, { kind: 'calendar', key })}
    {/each}
  </div>
{/if}
<div class="dates">
  <label>
    <span>From</span>
    <input type="date" bind:value={from} min={bounds?.from} max={to || bounds?.to} />
  </label>
  <label>
    <span>To</span>
    <input type="date" bind:value={to} min={from || bounds?.from} max={bounds?.to} />
  </label>
</div>
<div class="actions">
  {#if mode === 'shared' && $sharedRange}
    <button type="button" onclick={reset}>Reset</button>
  {/if}
  <button type="button" class="apply" disabled={!valid} onclick={apply}>Apply</button>
</div>

<style>
  .options {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 4px;
    margin-bottom: 0.85rem;
  }
  .options button {
    padding-inline: 0;
  }
  .options button:first-child {
    grid-column: 1 / -1;
  }
  .dates {
    display: grid;
    gap: 0.6rem;
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.78rem;
    color: var(--text-muted);
  }
  input,
  button {
    min-width: 0;
    padding: 0.4rem 0.5rem;
    border: 0;
    border-radius: var(--r-xs);
    font-family: var(--font-mono);
    font-size: 0.72rem;
    color: var(--text);
  }
  input {
    background: var(--surface1);
  }
  button {
    background: transparent;
    white-space: nowrap;
    cursor: pointer;
  }
  button:hover:not(:disabled),
  button[aria-pressed='true'] {
    background: var(--surface1);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.4rem;
    margin-top: 0.85rem;
  }
  button.apply,
  button.apply:hover:not(:disabled) {
    background: var(--accent-text);
    color: var(--accent-contrast);
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
