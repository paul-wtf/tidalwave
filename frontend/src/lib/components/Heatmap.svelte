<script lang="ts">
  import type { Heatmap } from '#lib/api/client.ts';
  import type { Span } from '#lib/days.ts';
  import { formatCount, formatLongDate } from '#lib/format.ts';
  import { historyHref } from '#lib/links.ts';
  import TipHead from './TipHead.svelte';

  let { heatmap, base = '', selection = null }:
    { heatmap: Heatmap; base?: string; selection?: Span | null } = $props();

  const CELL = 12;
  const STEP = 14;
  const DAY_MS = 86_400_000;

  const utc = (s: string) => {
    const [y, m, d] = s.split('-').map(Number);
    return Date.UTC(y, m - 1, d);
  };
  const mondayIndex = (ms: number) => (new Date(ms).getUTCDay() + 6) % 7;
  const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);

  const cells = $derived.by(() => {
    const counts = new Map(heatmap.days.map((d) => [d.date, d.listens]));
    const first = utc(heatmap.start);
    const last = utc(heatmap.end);
    const offset = mondayIndex(first);
    const max = Math.max(0, ...counts.values());
    const out: { date: string; listens: number; level: number; col: number; row: number }[] = [];
    for (let t = first, i = 0; t <= last; t += DAY_MS, i++) {
      const date = iso(t);
      const listens = counts.get(date) ?? 0;
      const level = listens === 0 ? 0 : Math.min(4, Math.ceil((listens / max) * 4));
      out.push({ date, listens, level, col: Math.floor((i + offset) / 7), row: (i + offset) % 7 });
    }
    return out;
  });
  const columns = $derived(cells.length ? cells[cells.length - 1].col + 1 : 0);

  const uid = $props.id();
  const summaryId = `${uid}-summary`;
  const summary = $derived.by(() => {
    const active = cells.filter((c) => c.listens > 0);
    if (active.length === 0) return `No listens on any of ${formatCount(cells.length)} days`;
    const total = active.reduce((sum, c) => sum + c.listens, 0);
    const busiest = active.reduce((a, b) => (b.listens > a.listens ? b : a));
    return (
      `${formatCount(total)} ${total === 1 ? 'listen' : 'listens'} on ${formatCount(active.length)} ` +
      `of ${formatCount(cells.length)} days · busiest ${formatLongDate(`${busiest.date}T00:00:00`, null)} ` +
      `with ${formatCount(busiest.listens)}`
    );
  });
  let activeTip = $state<string | null>(null);

  /** Where the year is wider than the screen, the selection at its end is what counts. */
  function toEnd(box: HTMLElement) {
    void heatmap;
    box.scrollLeft = box.scrollWidth;
  }
</script>

<section>
  <TipHead
    title="Listening heatmap"
    note={selection ? 'bright cells lie inside the selected range' : undefined}
    tip={activeTip}
  />
  <div
    class="scroll"
    role="group"
    aria-label="Heatmap days"
    onpointerleave={() => (activeTip = null)}
    {@attach toEnd}
  >
    <svg
      role="img"
      aria-label="Listens per day, {heatmap.start} to {heatmap.end}"
      aria-describedby={summaryId}
      width="100%"
      style="min-width: {columns * STEP}px; max-width: {columns * STEP * 2}px"
      viewBox="0 0 {columns * STEP} {7 * STEP}"
    >
      {#each cells as c (c.date)}
        {@const label = `${c.date}: ${c.listens} ${c.listens === 1 ? 'listen' : 'listens'}`}
        <a
          href={historyHref(base, { date: c.date })}
          aria-label={label}
          onpointerenter={() => (activeTip = label)}
          onfocus={() => (activeTip = label)}
          onblur={() => (activeTip = null)}
        >
          <rect
            class="l{c.level}"
            class:out={selection && (c.date < selection.from || c.date > selection.to)}
            data-level={c.level}
            x={c.col * STEP}
            y={c.row * STEP}
            width={CELL}
            height={CELL}
            rx="2"
          >
            <title>{label}</title>
          </rect>
        </a>
      {/each}
    </svg>
  </div>
  <p class="sr-only" id={summaryId}>{summary}</p>
</section>

<style>
  .scroll {
    overflow-x: auto;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: 0;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }
  svg {
    display: block;
    height: auto;
  }
  .l0 {
    fill: var(--surface0);
  }
  .l1 {
    fill: color-mix(in srgb, var(--accent) 25%, var(--surface0));
  }
  .l2 {
    fill: color-mix(in srgb, var(--accent) 50%, var(--surface0));
  }
  .l3 {
    fill: color-mix(in srgb, var(--accent) 75%, var(--surface0));
  }
  .l4 {
    fill: var(--accent);
  }
  .out {
    opacity: 0.55;
  }
</style>
