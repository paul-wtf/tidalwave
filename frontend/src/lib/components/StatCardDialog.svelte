<script lang="ts">
  import { onMount } from 'svelte';
  import { theme } from '#lib/stores/theme.ts';
  import {
    CARD_H,
    CARD_W,
    drawStatCard,
    type CardFlavor,
    type StatCardData
  } from '#lib/statCard.ts';

  let { data, onclose }: { data: StatCardData; onclose: () => void } = $props();

  let flavor = $state<CardFlavor>($theme === 'latte' ? 'latte' : 'mocha');
  let dialog: HTMLDialogElement | undefined = $state();
  let canvas: HTMLCanvasElement | undefined = $state();

  onMount(() => dialog?.showModal());

  $effect(() => {
    const target = canvas;
    const f = flavor;
    const d = data;
    if (!target) return;
    target.width = CARD_W;
    target.height = CARD_H;
    const ctx = target.getContext('2d');
    if (!ctx) return;
    drawStatCard(ctx, d, f);
  });

  function download() {
    canvas?.toBlob((blob) => {
      if (!blob) return;
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `tidalwave-${data.kind}-${flavor}.png`;
      a.click();
      URL.revokeObjectURL(url);
    }, 'image/png');
  }

  function onDialogClick(e: MouseEvent) {
    if (e.target === dialog) dialog?.close();
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} aria-labelledby="stat-card-title" {onclose} onclick={onDialogClick}>
  <div class="body">
    <div class="head">
      <h2 id="stat-card-title">Stat card</h2>
      <button type="button" class="close" aria-label="Close" onclick={() => dialog?.close()}>×</button>
    </div>
    <fieldset>
      <legend>Theme</legend>
      <label>
        <input type="radio" name="card-flavor" value="mocha" bind:group={flavor} />
        <span>Mocha</span>
      </label>
      <label>
        <input type="radio" name="card-flavor" value="latte" bind:group={flavor} />
        <span>Latte</span>
      </label>
    </fieldset>
    <canvas bind:this={canvas} data-testid="stat-card-canvas" aria-label="Stat card preview"></canvas>
    <button type="button" class="download" onclick={download}>Download PNG</button>
  </div>
</dialog>

<style>
  dialog {
    padding: 0;
    border: 0;
    border-radius: var(--r-lg);
    background: var(--base);
    color: var(--text);
    box-shadow: var(--glass-shadow);
    width: min(26rem, calc(100vw - 2rem));
    max-height: calc(100dvh - 2rem);
  }
  dialog::backdrop {
    background: color-mix(in srgb, var(--crust) 75%, transparent);
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
    padding: 1.2rem 1.3rem 1.3rem;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  h2 {
    margin: 0;
    font-size: 1.2rem;
  }
  fieldset {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    float: left;
    margin-right: 0.6rem;
    font-size: 0.78rem;
    color: var(--text-muted);
  }
  label {
    cursor: pointer;
  }
  label input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  label span {
    display: block;
    padding: 0.35rem 0.8rem;
    border-radius: var(--r-sm);
    background: var(--surface0);
    font-family: var(--font-mono);
    font-size: 0.8rem;
  }
  label input:checked + span {
    background: var(--accent);
    color: var(--accent-contrast);
  }
  canvas {
    width: 100%;
    height: auto;
    border-radius: var(--r-sm);
    background: var(--mantle);
  }
  .close,
  .download {
    border: 0;
    border-radius: var(--r-sm);
    cursor: pointer;
    font: inherit;
  }
  .close {
    background: transparent;
    color: var(--text-muted);
    font-size: 1.4rem;
    line-height: 1;
    padding: 0.2rem 0.4rem;
  }
  .download {
    background: var(--accent);
    color: var(--accent-contrast);
    font-weight: 600;
    padding: 0.6rem 1rem;
  }
</style>
