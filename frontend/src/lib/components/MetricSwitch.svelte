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

<div class="segments" role="radiogroup" aria-label="Metric">
  {#each CHOICES as { value, label } (value)}
    <label>
      <input type="radio" {name} {value} bind:group={metric} />
      <span>{label}</span>
    </label>
  {/each}
</div>

<style>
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
  input:focus-visible + span {
    outline: 2px solid var(--accent-text);
    outline-offset: 2px;
  }
</style>
