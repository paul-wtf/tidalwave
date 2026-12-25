<script lang="ts">
  import type { Metric } from '#lib/overview.ts';

  let { metric = $bindable() }: { metric: Metric } = $props();

  const CHOICES: { value: Metric; label: string }[] = [
    { value: 'listens', label: 'songs' },
    { value: 'seconds', label: 'time' },
    { value: 'artists', label: 'artists' }
  ];
  const name = $props.id();
</script>

<div class="switch" role="radiogroup" aria-label="Metric">
  {#each CHOICES as { value, label } (value)}
    <label>
      <input type="radio" {name} {value} bind:group={metric} />
      <span>{label}</span>
    </label>
  {/each}
</div>

<style>
  .switch {
    display: inline-flex;
    gap: 2px;
    padding: 3px;
    border-radius: var(--r-sm);
    background: color-mix(in srgb, var(--base) 80%, transparent);
  }
  label {
    position: relative;
  }
  input {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    margin: 0;
    opacity: 0;
    cursor: pointer;
  }
  span {
    display: block;
    padding: 4px 11px;
    border-radius: var(--r-xs);
    color: var(--text-muted);
    font-size: 12px;
    line-height: 16px;
  }
  label:hover span {
    color: var(--text);
  }
  input:checked + span {
    background: var(--surface0);
    color: var(--text);
  }
  input:focus-visible + span {
    outline: 2px solid var(--accent-text);
    outline-offset: 2px;
  }
</style>
