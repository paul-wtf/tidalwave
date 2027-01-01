<script lang="ts">
  import type { TasteEvolution } from '#lib/api/client.ts';
  import { areaName, textMeasure } from '#lib/areaName.ts';
  import { formatCount } from '#lib/format.ts';
  import SectionHead from './SectionHead.svelte';

  let {
    evolution,
    onBucketChange
  }: {
    evolution: TasteEvolution;
    onBucketChange?: (bucket: 'month' | 'year') => void;
  } = $props();

  let mode = $state<'genres' | 'decades'>('genres');
  let selected = $state<string | null>(null);
  let hovered = $state<string | null>(null);
  let width = $state(0);
  let layer = $state<HTMLElement>();
  let fontsArrived = $state(0);

  const active = $derived(mode === 'genres' ? evolution.genres : evolution.decades);

  const W = 680;
  const H = 200;
  const PAD_Y = 12;

  const polygons = $derived.by(() => {
    const periods = active.periods;
    const series = active.series;
    if (periods.length < 2 || series.length === 0) return [];
    const totals = periods.map((_, i) =>
      series.reduce((sum, s) => sum + (s.values[i] ?? 0), 0)
    );
    const maxTotal = Math.max(1, ...totals);
    const xOf = (i: number) => (i / (periods.length - 1)) * W;
    const yOf = (v: number) => H - PAD_Y - (v / maxTotal) * (H - PAD_Y * 2);
    const pointsOf = (ys: number[]) => ys.map((y, i) => `${xOf(i).toFixed(1)},${y.toFixed(1)}`);

    let lower = new Array<number>(periods.length).fill(0);
    return series.map((s) => {
      const upper = lower.map((base, i) => base + (s.values[i] ?? 0));
      const [tops, bottoms] = [upper.map(yOf), lower.map(yOf)];
      lower = upper;
      return {
        name: s.name,
        tops,
        bottoms,
        edge: pointsOf(tops).join(' '),
        points: [...pointsOf(tops), ...pointsOf(bottoms).reverse()].join(' '),
        total: s.values.reduce((a, b) => a + b, 0)
      };
    });
  });

  const names = $derived.by(() => {
    void fontsArrived;
    if (!layer || !width) return [];
    const { fontSize, fontFamily } = getComputedStyle(layer);
    const measure = textMeasure(`${fontSize} ${fontFamily}`);
    return polygons.flatMap(({ name, tops, bottoms }) => {
      const spot = areaName(tops, bottoms, width, measure(name));
      return spot ? [{ name, ...spot }] : [];
    });
  });

  // Measuring a name can itself start loading a font, so this waits again for new names.
  $effect(() => {
    if (!width || polygons.length === 0) return;
    void document.fonts?.ready.then(() => fontsArrived++);
  });

  const chosen = $derived(polygons.find((p) => p.name === selected));
  const shown = $derived(polygons.find((p) => p.name === hovered) ?? chosen);

  // An area that is removed under the mouse sends no pointerleave.
  $effect(() => {
    if (!polygons.some((p) => p.name === hovered)) hovered = null;
  });

  function listens(series: typeof shown): string {
    if (!series) return '';
    return `${series.name}: ${formatCount(series.total)} ${series.total === 1 ? 'listen' : 'listens'}`;
  }

  function changeMode(next: typeof mode) {
    if (next === mode) return;
    mode = next;
    selected = hovered = null;
  }

  function toggle(name: string) {
    selected = selected === name ? null : name;
  }

  function hover(event: PointerEvent, name: string | null) {
    if (event.pointerType === 'mouse') hovered = name;
  }

  function labelPeriod(iso: string): string {
    return evolution.bucket === 'year' ? iso.slice(0, 4) : iso.slice(0, 7);
  }
</script>

<section>
  <SectionHead title="Taste over time" level={3}>
    <div class="controls">
      <div class="switch" role="group" aria-label="Dimension">
        <button type="button" aria-pressed={mode === 'genres'} onclick={() => changeMode('genres')}>
          Genres
        </button>
        <button type="button" aria-pressed={mode === 'decades'} onclick={() => changeMode('decades')}>
          Decades
        </button>
      </div>
      {#if onBucketChange}
        <div class="switch" role="group" aria-label="Granularity">
          <button
            type="button"
            aria-pressed={evolution.bucket === 'month'}
            onclick={() => onBucketChange('month')}
          >
            Monthly
          </button>
          <button
            type="button"
            aria-pressed={evolution.bucket === 'year'}
            onclick={() => onBucketChange('year')}
          >
            Yearly
          </button>
        </div>
      {/if}
    </div>
  </SectionHead>

  {#if polygons.length === 0}
    <p class="empty">Need at least two periods of tagged listens to draw this chart.</p>
  {:else}
    <div class="chart" bind:clientWidth={width}>
      <div class={['names', { lit: shown }]} aria-hidden="true" bind:this={layer}>
        {#each names as { name, x, y } (name)}
          <span class={{ shown: name === shown?.name }} style:left="{x}px" style:top="{y}px">{name}</span>
        {/each}
      </div>
      <svg
        class={{ lit: shown }}
        viewBox="0 0 {W} {H}"
        preserveAspectRatio="none"
        role="img"
        aria-label="Taste evolution stacked area chart"
      >
        {#each polygons as poly (poly.name)}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (the buttons below do the same) -->
          <polygon
            class={{ shown: poly === shown }}
            points={poly.points}
            onclick={() => toggle(poly.name)}
            onpointerenter={(event) => hover(event, poly.name)}
            onpointerleave={(event) => hover(event, null)}
          />
        {/each}
        {#each polygons.slice(0, -1) as poly (poly.name)}
          <polyline points={poly.edge} />
        {/each}
      </svg>
      <div class="axis">
        <span>{labelPeriod(active.periods[0])}</span>
        {#if active.periods.length > 2}
          {@const middle = Math.floor(active.periods.length / 2)}
          <span class="middle" style:left="{(middle / (active.periods.length - 1)) * 100}%">
            {labelPeriod(active.periods[middle])}
          </span>
        {/if}
        <span>{labelPeriod(active.periods[active.periods.length - 1])}</span>
      </div>
    </div>
    <p class="count" aria-hidden="true">{listens(shown)}</p>
    <p class="sr-only" role="status">{listens(chosen)}</p>
    <div class="switch series" role="group" aria-label="Series">
      {#each polygons as poly (poly.name)}
        <button type="button" aria-pressed={selected === poly.name} onclick={() => toggle(poly.name)}>
          {poly.name}
        </button>
      {/each}
    </div>
  {/if}
</section>

<style>
  .controls {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1.25rem;
  }
  .switch {
    display: flex;
    gap: 0.25rem;
  }
  .switch button {
    border: 0;
    border-radius: var(--r-xs);
    padding: 0.22rem 0.55rem;
    background: transparent;
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 0.72rem;
    cursor: pointer;
  }
  .switch button:hover {
    color: var(--text);
  }
  .switch button[aria-pressed='true'] {
    background: var(--surface0);
    color: var(--text);
  }
  .series {
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .series button {
    max-width: 100%;
    box-shadow: var(--glass-shadow);
    overflow-wrap: anywhere;
    text-align: left;
  }
  .chart {
    position: relative;
  }
  .names {
    position: absolute;
    z-index: 1;
    inset: 0;
    font-family: var(--font-mono);
    font-size: 11px;
    line-height: 16px;
    pointer-events: none;
  }
  .names span {
    position: absolute;
    transform: translate(-50%, -50%);
    color: var(--area-text);
    white-space: nowrap;
    transition: color var(--dur-fast) var(--ease-out);
  }
  .names.lit span {
    color: var(--text);
  }
  .names.lit .shown {
    color: var(--accent-contrast);
  }
  svg {
    display: block;
    width: 100%;
    height: 200px;
  }
  polygon {
    fill: var(--area);
    cursor: pointer;
    transition: fill var(--dur-fast) var(--ease-out);
  }
  .lit polygon {
    fill: var(--surface0);
  }
  .lit .shown {
    fill: var(--glow);
  }
  polyline {
    fill: none;
    stroke: var(--ground);
    stroke-width: 2px;
    vector-effect: non-scaling-stroke;
    pointer-events: none;
  }
  .axis {
    position: relative;
    display: flex;
    justify-content: space-between;
    font-size: 0.75rem;
    font-family: var(--font-mono);
    color: var(--text-dim);
    margin-top: 0.25rem;
  }
  .middle {
    position: absolute;
    transform: translateX(-50%);
  }
  .count {
    min-height: 1lh;
    margin: 0.75rem 0 0.35rem;
    color: var(--text-muted);
    font-size: 0.82rem;
    overflow-wrap: anywhere;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: 0;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
</style>
