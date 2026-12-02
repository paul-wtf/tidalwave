<script lang="ts">
  import type { TasteEvolution } from '#lib/api/client.ts';

  let {
    evolution,
    onBucketChange
  }: {
    evolution: TasteEvolution;
    onBucketChange?: (bucket: 'month' | 'year') => void;
  } = $props();

  let mode = $state<'genres' | 'decades'>('genres');

  const COLORS = [
    'var(--mauve, #cba6f7)',
    'var(--blue, #89b4fa)',
    'var(--teal, #94e2d5)',
    'var(--peach, #fab387)',
    'var(--pink, #f5c2e7)',
    'var(--yellow, #f9e2af)',
    'var(--overlay1, #7f849c)'
  ];

  const active = $derived(mode === 'genres' ? evolution.genres : evolution.decades);

  const W = 680;
  const H = 200;
  const PAD_X = 8;
  const PAD_Y = 12;

  const polygons = $derived.by(() => {
    const periods = active.periods;
    const series = active.series;
    if (periods.length < 2 || series.length === 0) return [];
    const totals = periods.map((_, i) =>
      series.reduce((sum, s) => sum + (s.values[i] ?? 0), 0)
    );
    const maxTotal = Math.max(1, ...totals);
    const xOf = (i: number) => PAD_X + (i / (periods.length - 1)) * (W - PAD_X * 2);
    const yOf = (v: number) => H - PAD_Y - (v / maxTotal) * (H - PAD_Y * 2);

    const lower = new Array<number>(periods.length).fill(0);
    return series.map((s, idx) => {
      const upper = lower.map((base, i) => base + (s.values[i] ?? 0));
      const topPts = upper.map((v, i) => `${xOf(i).toFixed(1)},${yOf(v).toFixed(1)}`);
      const botPts = lower
        .map((v, i) => `${xOf(i).toFixed(1)},${yOf(v).toFixed(1)}`)
        .reverse();
      for (let i = 0; i < periods.length; i++) lower[i] = upper[i];
      const total = s.values.reduce((a, b) => a + b, 0);
      return {
        name: s.name,
        color: COLORS[idx % COLORS.length],
        points: [...topPts, ...botPts].join(' '),
        total
      };
    });
  });

  function labelPeriod(iso: string): string {
    return evolution.bucket === 'year' ? iso.slice(0, 4) : iso.slice(0, 7);
  }
</script>

<section class="glass">
  <div class="head">
    <h2>Taste over time</h2>
    <div class="controls">
      <div class="pills" role="group" aria-label="Dimension">
        <button type="button" class:active={mode === 'genres'} onclick={() => (mode = 'genres')}>
          Genres
        </button>
        <button type="button" class:active={mode === 'decades'} onclick={() => (mode = 'decades')}>
          Decades
        </button>
      </div>
      {#if onBucketChange}
        <div class="pills" role="group" aria-label="Granularity">
          <button
            type="button"
            class:active={evolution.bucket === 'month'}
            onclick={() => onBucketChange('month')}
          >
            Monthly
          </button>
          <button
            type="button"
            class:active={evolution.bucket === 'year'}
            onclick={() => onBucketChange('year')}
          >
            Yearly
          </button>
        </div>
      {/if}
    </div>
  </div>

  {#if polygons.length === 0}
    <p class="empty">Need at least two periods of tagged listens to draw this chart.</p>
  {:else}
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="Taste evolution stacked area chart">
      {#each polygons as poly (poly.name)}
        <polygon points={poly.points} fill={poly.color} fill-opacity="0.72">
          <title>{poly.name}: {poly.total} listens</title>
        </polygon>
      {/each}
    </svg>
    <div class="axis">
      <span>{labelPeriod(active.periods[0])}</span>
      {#if active.periods.length > 2}
        <span>{labelPeriod(active.periods[Math.floor(active.periods.length / 2)])}</span>
      {/if}
      <span>{labelPeriod(active.periods[active.periods.length - 1])}</span>
    </div>
    <ul class="legend">
      {#each polygons as poly (poly.name)}
        <li>
          <span class="swatch" style:background={poly.color}></span>
          <span>{poly.name}</span>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  section {
    padding: 1.4rem 1.5rem;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
    margin-bottom: 1rem;
  }
  h2 {
    font-size: 1.35rem;
    margin: 0;
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .pills {
    display: inline-flex;
    background: var(--surface0);
    border-radius: 999px;
    padding: 0.15rem;
    gap: 0.15rem;
  }
  .pills button {
    border: 0;
    background: transparent;
    color: var(--text-muted);
    font: inherit;
    font-size: 0.78rem;
    padding: 0.25rem 0.65rem;
    border-radius: 999px;
    cursor: pointer;
  }
  .pills button.active {
    background: var(--accent-soft, var(--surface2));
    color: var(--accent-text, var(--text));
    font-weight: 600;
  }
  svg {
    display: block;
    width: 100%;
    height: 200px;
  }
  .axis {
    display: flex;
    justify-content: space-between;
    font-size: 0.75rem;
    font-family: var(--font-mono);
    color: var(--text-dim);
    margin-top: 0.25rem;
  }
  .legend {
    list-style: none;
    margin: 0.75rem 0 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1rem;
    font-size: 0.82rem;
    color: var(--text-muted);
  }
  .legend li {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .swatch {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    flex-shrink: 0;
  }
  .empty {
    color: var(--text-dim);
    margin: 0;
  }
</style>
