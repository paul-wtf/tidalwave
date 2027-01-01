<script lang="ts">
  import type { Snippet } from 'svelte';
  import { LATTE_TEXT_LIGHTNESS } from '#lib/coverColor.ts';
  import type { SentencePart } from '#lib/overview.ts';
  import {
    HERO, HERO_PHONE, nearestIndex, ridgeArea, ridgeLine, ridgePoints, SMALL, type Point, type RidgeBox
  } from '#lib/ridge.ts';
  import { phone } from '#lib/stores/shell.ts';
  import { theme } from '#lib/stores/theme.ts';
  import { smooth } from '#lib/strip.ts';

  let {
    size = 'title', height, eyebrow, title, titleSize, statement, unit, sentence = [], meta = [],
    series = null, behind = [], behindLabel, max, marker = null, tip, flip = 'left', accent,
    loading = false, image, side, tools, children
  }: {
    size?: 'title' | 'small' | 'hero';
    height?: number;
    eyebrow: string;
    title?: string;
    /** The most px the title may have; the fit in two lines can make it smaller. */
    titleSize?: number;
    statement?: string;
    unit?: string;
    sentence?: SentencePart[];
    meta?: SentencePart[][];
    series?: number[] | null;
    behind?: number[][];
    behindLabel?: string;
    max?: number;
    marker?: { index: number; label: string; text: string } | null;
    tip?: (index: number) => { label: string; value: string };
    flip?: 'left' | 'right';
    accent?: string;
    loading?: boolean;
    image?: Snippet;
    side?: Snippet;
    tools?: Snippet;
    children?: Snippet;
  } = $props();

  const uid = $props.id();
  const FALLBACK_WIDTH = 1224;
  const MIN_VALUES = 3;
  const MOON = { halo: 54, disc: 22, lift: 70, gap: 38 };
  const MOON_PHONE = { halo: 30, disc: 12, lift: 34, gap: 22 };
  const EDGE = 8;
  const COLUMN = 1240;
  const COLUMN_PAD = 44;
  const CLEARANCE = 16;
  const NARROW_LABEL = 110;
  /** Every glyph of JetBrains Mono is 0.6 em wide, so text can be measured by counting. */
  const GLYPH = 0.6;
  const LABEL_PX = 11;
  const BEHIND_LABEL_INSET = 14;
  const BEHIND_LABEL_TOP = 375;
  /** The dimming reaches this far around the text, so that its soft edge lies outside. */
  const DIM = { pad: 12, blur: 8 };
  /** Desktop: the band above belongs to the headline and the tools. */
  const HOVER_TOP = 150;

  const hero = $derived(size === 'hero');
  const stacked = $derived(hero && $phone);

  let measured = $state(0);
  let columnHeight = $state(0);
  let tipWidth = $state(0);
  let ridge: HTMLDivElement | undefined = $state();
  let main: HTMLDivElement | undefined = $state();
  let covered = $state.raw<{ x: number; y: number; width: number; height: number }[]>([]);
  let hovered = $state<number | null>(null);
  const width = $derived(measured || FALLBACK_WIDTH);

  type Shape = {
    series: number[]; behind: number[][]; behindLabel?: string; max: number;
    marker: typeof marker; flip: 'left' | 'right';
  };
  let settled: Shape | undefined;
  const shape = $derived.by(() => {
    if (series || !loading || !settled) {
      const values = series ?? [];
      settled = {
        series: values, behind, behindLabel, max: max ?? Math.max(0, ...values), marker, flip
      };
    }
    return settled;
  });

  const layout = $derived.by((): { height: number; front: RidgeBox; behind: RidgeBox[] } => {
    if (!hero) {
      const floor = SMALL.swing + 2;
      return { height: floor + SMALL.lift, front: { width, floor, swing: SMALL.swing }, behind: [] };
    }
    if ($phone) {
      return {
        height: HERO_PHONE.height,
        front: { width, ...HERO_PHONE.front },
        behind: [{ width, ...HERO_PHONE.near }]
      };
    }
    return {
      height: HERO.height,
      front: { width, ...HERO.front },
      behind: [{ width, ...HERO.near }, { width, ...HERO.far }]
    };
  });

  const drawn = $derived(size !== 'title' && shape.series.length >= MIN_VALUES);
  const front = $derived(drawn ? ridgePoints(shape.series, shape.max, layout.front) : []);
  const back = $derived(
    shape.behind.slice(0, layout.behind.length).map((values, i) => {
      const spread = values.length === 1 ? [values[0], values[0]] : smooth(values, 2);
      return ridgePoints(spread, Math.max(shape.max, ...spread), layout.behind[i]);
    })
  );

  const behindNote = $derived.by(() => {
    if (!drawn || stacked || !shape.behindLabel || !back[0]?.length) return null;
    const right = shape.flip === 'right';
    const end = right ? back[0][back[0].length - 1] : back[0][0];
    const y = end[1] - 9;
    if (end[1] <= BEHIND_LABEL_TOP || y - LABEL_PX < columnHeight) return null;
    const reach = BEHIND_LABEL_INSET + shape.behindLabel.length * LABEL_PX * GLYPH;
    const step = width / (front.length - 1);
    const covered = front.some(([x, top]) => (right ? width - x : x) < reach + step && top < y + 3);
    if (covered) return null;
    return { x: right ? width - BEHIND_LABEL_INSET : BEHIND_LABEL_INSET, y, right };
  });

  const moon = $derived.by(() => {
    const point: Point | undefined = hero && shape.marker ? front[shape.marker.index] : undefined;
    if (!point || !shape.marker) return null;
    const { label, text } = shape.marker;
    const look = $phone ? MOON_PHONE : MOON;
    const [x, top] = point;
    const need = Math.max(label.length * 12, text.length * LABEL_PX) * GLYPH;
    const room = { left: x - look.gap - EDGE, right: width - x - look.gap - EDGE };
    const away = shape.flip === 'right' && !$phone ? 'left' : 'right';
    const other = away === 'left' ? 'right' : 'left';
    const to = room[away] >= need || room[away] >= room[other] ? away : other;

    const inset = Math.max(0, (width - COLUMN) / 2) + COLUMN_PAD;
    const beside = (shape.flip === 'right' ? width - x : x) - inset - CLEARANCE;
    const largest = Math.max(84, Math.min(128, width * 0.1046));
    const headline = (statement?.length ?? 0) * largest * 0.55 + (unit ? unit.length + 1 : 0) * 21 * GLYPH;
    const wraps = !$phone && to === other && beside - look.gap - need < headline;
    const labelWidth = wraps ? Math.min(need, NARROW_LABEL) : need;
    return {
      ...look, x, y: top - look.lift, label, text, to,
      room: Math.floor(wraps ? Math.min(room[to], NARROW_LABEL) : room[to]),
      free: Math.max(0, Math.floor(beside - (to === other ? look.gap + labelWidth : look.disc))),
      offset: (to === 'left' ? width - x : x) + look.gap,
      start: x <= width / 5 && room.left < need,
      end: x >= (width * 4) / 5 && room.right < need
    };
  });

  /** Where the text stands on the ridge, row by row. The rows are as wide as their text. */
  $effect(() => {
    if (!hero || stacked || !main || !ridge) {
      covered = [];
      return;
    }
    // These move the rows without changing the size of any.
    void [shape.flip, width, columnHeight];
    const [text, ground] = [main, ridge];
    const rows = () => [...text.querySelectorAll('h1, .sentence, .meta, .more > *')];
    const measure = () => {
      const origin = ground.getBoundingClientRect();
      covered = rows().map((row) => row.getBoundingClientRect()).filter((box) => box.width > 0).map((box) => ({
        x: box.left - origin.left - DIM.pad,
        y: box.top - origin.top - DIM.pad,
        width: box.width + 2 * DIM.pad,
        height: box.height + 2 * DIM.pad
      }));
    };
    const sizes = new ResizeObserver(measure);
    const watch = () => {
      sizes.disconnect();
      for (const row of rows()) sizes.observe(row);
      measure();
    };
    const content = new MutationObserver(watch);
    content.observe(text, { childList: true, subtree: true });
    watch();
    return () => {
      sizes.disconnect();
      content.disconnect();
    };
  });

  const hover = $derived.by(() => {
    if (!hero || !tip || loading || hovered === null || !front[hovered]) return null;
    const [x, y] = front[hovered];
    const half = tipWidth / 2;
    return {
      x, y, ...tip(hovered),
      left: Math.max(half + EDGE, Math.min(width - half - EDGE, x))
    };
  });

  function onpointermove(e: PointerEvent) {
    if (!ridge) return;
    const box = ridge.getBoundingClientRect();
    hovered = e.clientY - box.top < ($phone ? 0 : HOVER_TOP)
      ? null
      : nearestIndex(e.clientX - box.left, width, front.length);
  }

  /** Lines the browser makes of `text` when `room` characters fit in one. */
  function lineCount(text: string, room: number): number {
    let lines = 1;
    let used = 0;
    for (const piece of text.split(/(?<=[\s-])/)) {
      const length = piece.trimEnd().length;
      if (used > 0 && used + length > room) {
        lines += 1;
        used = 0;
      }
      const more = Math.max(0, Math.ceil(length / room) - 1);
      lines += more;
      used += piece.length - more * room;
    }
    return lines;
  }

  /** Characters per line that hold the title in two lines: with whole words, and with one broken. */
  function twoLines(text: string): { whole: number; broken: number } {
    const line = text.trim().replace(/\s+/g, ' ');
    let broken = Math.max(1, Math.ceil(line.length / 2));
    while (lineCount(line, broken) > 2) broken += 1;
    const longest = Math.max(...line.split(/(?<=[\s-])/).map((piece) => piece.trimEnd().length));
    return { whole: Math.max(broken, longest), broken };
  }

  const fit = $derived(twoLines(title ?? ''));

  const accentText = $derived(
    accent && ($theme === 'latte' ? `oklch(from ${accent} min(l, ${LATTE_TEXT_LIGHTNESS}) c h)` : accent)
  );
</script>

{#snippet parts(list: SentencePart[])}
  {#each list as part, i (i)}
    {#if part.href}<a class={part.tone} href={part.href}>{part.text}</a>{:else if part.strong}<strong class={part.tone}>{part.text}</strong>{:else if part.tone}<span class={part.tone}>{part.text}</span>{:else}{part.text}{/if}
  {/each}
{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
  class="page-head"
  data-size={size}
  data-flip={shape.flip}
  aria-busy={loading}
  style:height={hero ? (stacked ? undefined : `${HERO.height}px`) : size === 'small' && height ? `${height}px` : undefined}
  style:--accent={accent}
  style:--accent-text={accentText}
  style:--glow={accent}
  bind:clientWidth={measured}
  {onpointermove}
  onpointerleave={() => (hovered = null)}
  onpointercancel={() => (hovered = null)}
>
  <div class="column" class:beside={side} bind:clientHeight={columnHeight}>
    {#if image}<div class="image">{@render image()}</div>{/if}
    <p class="eyebrow">{eyebrow}</p>
    <div class="main" style:--free={moon && !stacked ? `${moon.free}px` : undefined} bind:this={main}>
      {#if statement !== undefined}
        <h1
          class="statement"
          style:--glyphs={statement.length}
          style:--unit-glyphs={unit ? unit.length + 1 : 0}
        >
          <span class="number">{statement}</span>{#if unit}<span class="unit">{` ${unit}`}</span>{/if}
        </h1>
      {:else}
        <h1
          class="name"
          title={size === 'small' ? title : undefined}
          style:--glyphs={fit.whole}
          style:--broken-glyphs={fit.broken}
          style:--title-size={titleSize && `${titleSize}px`}
        >{title}</h1>
      {/if}
      {#if sentence.length}<p class="sentence">{@render parts(sentence)}</p>{/if}
      {#if meta.length}
        <p class="meta">{#each meta as item, i (i)}{#if i}{' · '}{/if}{@render parts(item)}{/each}</p>
      {/if}
      {#if children}<div class="more">{@render children()}</div>{/if}
    </div>
    {#if side || tools}
      <div class="aside">
        {#if tools}<div class="tools">{@render tools()}</div>{/if}
        {@render side?.()}
      </div>
    {/if}
  </div>

  {#if drawn && series && tip}
    <ol class="sr-only" aria-label="Values in the chart">
      {#each series, i (i)}
        {@const { label, value } = tip(i)}
        <li>{label}: {value}</li>
      {/each}
    </ol>
  {/if}

  {#if drawn}
    <div class="ridge" class:loading style:height="{layout.height}px" bind:this={ridge}>
      <svg
        viewBox="0 0 {width} {layout.height}"
        height={layout.height}
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        {#if covered.length}
          <filter id="{uid}-soft" filterUnits="userSpaceOnUse" x="0" y="0" {width} height={layout.height}>
            <feGaussianBlur stdDeviation={DIM.blur} />
          </filter>
          <mask id="{uid}-text" maskUnits="userSpaceOnUse" x="0" y="0" {width} height={layout.height}>
            <rect {width} height={layout.height} fill="white" />
            <g opacity="0.75" filter="url(#{uid}-soft)">
              {#each covered as box, i (i)}<rect {...box} />{/each}
            </g>
          </mask>
        {/if}
        {#if moon}
          <circle class="halo" cx={moon.x} cy={moon.y} r={moon.halo} />
          <circle class="disc" cx={moon.x} cy={moon.y} r={moon.disc} />
        {/if}
        {#each back.map((points, i) => ({ points, i })).reverse() as { points, i } (i)}
          {#if points.length}<path class="behind" class:far={i > 0} d={ridgeArea(points, layout.height)} />{/if}
        {/each}
        <path class="ground" d={ridgeArea(front, layout.height)} />
        <path class="front" d={ridgeLine(front)} mask={covered.length ? `url(#${uid}-text)` : undefined} />
        {#if behindNote}
          <text class="behind-label" x={behindNote.x} y={behindNote.y} text-anchor={behindNote.right ? 'end' : 'start'}>{shape.behindLabel}</text>
        {/if}
        {#if hover}
          <line class="hair" x1={hover.x} x2={hover.x} y1={hover.y} y2={layout.height} />
          <circle class="dot" cx={hover.x} cy={hover.y} r="5" />
        {/if}
      </svg>
      {#if moon}
        <div
          class="moon-label"
          class:start={moon.start}
          class:end={moon.end}
          style:top="{moon.y}px"
          style:left={moon.to === 'right' ? `${moon.offset}px` : undefined}
          style:right={moon.to === 'left' ? `${moon.offset}px` : undefined}
          style:text-align={moon.to === 'left' ? 'right' : 'left'}
          style:max-width="{moon.room}px"
        >
          <b>{moon.label}</b>
          <span>{moon.text}</span>
        </div>
      {/if}
      {#if hover}
        <div class="tip" style:left="{hover.left}px" style:top="{hover.y - 16}px" bind:offsetWidth={tipWidth}>
          <span>{hover.label}</span>
          <b>{hover.value}</b>
        </div>
      {/if}
    </div>
  {/if}
</header>

<style>
  .page-head {
    --content: calc(100vw - var(--viewport-left) - var(--viewport-right));
    position: relative;
    isolation: isolate;
    /* Taller than its height when the text needs it: the ridge hangs on the lower edge. */
    min-height: min-content;
    overflow-x: clip;
  }
  .page-head:not([data-size='title']) {
    background: linear-gradient(var(--hero-top) 30%, var(--hero-bottom));
  }

  .column {
    position: relative;
    z-index: 1;
    display: grid;
    grid-template: 'image eyebrow aside' auto 'image main aside' 1fr / auto minmax(0, 1fr) auto;
    max-width: 1240px;
    margin: 0 auto;
    padding: 34px 44px 0;
  }
  /* The height of the small ridge (SMALL in lib/ridge.ts), which the text must not reach. */
  [data-size='small'] .column {
    padding-bottom: 102px;
  }
  [data-size='small'] .column:has(.more) {
    padding-bottom: 108px;
  }
  .image {
    grid-area: image;
    margin-right: 24px;
  }
  .eyebrow {
    grid-area: eyebrow;
    margin: 0;
    font-size: 11px;
    overflow-wrap: anywhere;
  }
  /* The type sizes below are shares of this width (cqw). */
  .main {
    /* --free ends at the moon; narrower than 320 px the text rather runs behind it. */
    --text-room: min(100%, max(320px, var(--free, 100%)));
    grid-area: main;
    container-type: inline-size;
  }
  /* As wide as the text, because the line of the ridge is dimmed behind these boxes. */
  h1,
  .sentence,
  .meta,
  .more > :global(*) {
    width: fit-content;
  }
  .aside {
    grid-area: aside;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 12px;
    margin-left: 24px;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }

  h1 {
    margin-top: 2px;
    color: var(--text);
    font-weight: 800;
  }
  .statement {
    --largest: clamp(72px, var(--content) * 0.085, 104px);
    font-size: 21px;
    line-height: 1.3;
    letter-spacing: -0.01em;
    white-space: nowrap;
  }
  [data-size='hero'] .statement {
    --largest: clamp(84px, var(--content) * 0.1046, 128px);
  }
  .number {
    --unit-width: var(--unit-glyphs) * 0.6em;
    --number-em: (var(--glyphs) * 0.55);
    /* --free ends at the moon; below 56 px the number rather touches it than shrinks on. */
    font-size: min(
      var(--largest),
      (100cqw - var(--unit-width)) / var(--number-em),
      max(56px, (var(--free, 100cqw) - var(--unit-width)) / var(--number-em))
    );
    line-height: 1;
    letter-spacing: -0.06em;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .unit {
    color: var(--text-muted);
    font-weight: 500;
  }
  .name {
    --largest: clamp(56px, var(--content) * 0.0687, 84px);
    /* A glyph is 0.545 em here; the rest is for browsers that round it to whole pixels.
       Below 24 px a long word is rather broken than made smaller. */
    font-size: max(
      14px,
      min(
        var(--largest),
        var(--title-size, var(--largest)),
        100cqw / (var(--broken-glyphs) * 0.575),
        max(24px, 100cqw / (var(--glyphs) * 0.575))
      )
    );
    /* Only a title of 14 px can be cut, and there the accents of the hidden third line would show. */
    line-height: max(1em, 20px);
    letter-spacing: -0.055em;
    overflow-wrap: anywhere;
  }
  [data-size='small'] .name {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    /* Accents and descenders reach out of a line of height 1, and overflow cuts at the padding.
       None below at 14 px: a cut title would show the accents of its third line there. */
    --below: min(0.12em, max(0px, 1em - 14px));
    margin-top: calc(2px - 0.2em);
    margin-bottom: calc(-1 * var(--below));
    padding: 0.2em 0.06em var(--below) 0;
  }

  .sentence {
    max-width: min(640px, var(--text-room));
    margin: 6px 0 0;
    color: var(--text-muted);
    font-size: 21px;
    font-weight: 650;
    line-height: 1.3;
    letter-spacing: -0.025em;
    overflow-wrap: anywhere;
  }
  .sentence strong {
    color: var(--accent-text);
    font-weight: inherit;
  }
  .meta {
    max-width: min(640px, var(--text-room));
    margin: 8px 0 0;
    color: var(--text-muted);
    font-size: 13.5px;
    overflow-wrap: anywhere;
  }
  .meta strong {
    color: var(--text);
    font-weight: 650;
  }
  .sentence a,
  .meta a {
    color: var(--accent-text);
    text-decoration-thickness: 1px;
    text-underline-offset: 0.2em;
  }
  .page-head .up {
    color: var(--success-text);
  }
  .page-head .down {
    color: var(--accent-text);
  }
  .more {
    margin-top: 12px;
  }
  /* .main lifts this above a max-width that the child sets itself. */
  .main .more > :global(*) {
    max-width: var(--text-room);
  }
  [data-size='title'] .more > :global(p) {
    max-width: min(640px, 100%);
    margin: 0 0 8px;
    color: var(--text-muted);
    font-size: 13.5px;
    line-height: 1.55;
    overflow-wrap: anywhere;
  }
  [data-size='title'] .more > :global(p:last-child) {
    margin-bottom: 0;
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: 0;
    padding: 0;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }

  .ridge {
    position: absolute;
    inset: auto 0 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }
  .ridge.loading {
    opacity: 0.45;
  }
  svg {
    display: block;
    width: 100%;
    overflow: visible;
  }
  path {
    transition: d var(--dur) var(--ease-out);
  }
  .ground {
    fill: var(--ground);
  }
  .front {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .behind {
    fill: var(--ridge-1);
  }
  .behind.far {
    fill: var(--ridge-2);
  }
  .behind-label {
    fill: var(--text-dim);
    font-size: 11px;
  }
  .halo,
  .disc {
    fill: var(--glow);
  }
  .halo {
    opacity: 0.07;
  }
  .hair {
    stroke: var(--overlay0);
    opacity: 0.6;
  }
  .dot {
    fill: var(--text);
    stroke: var(--hero-top);
    stroke-width: 2;
  }
  .moon-label {
    position: absolute;
    width: max-content;
    transform: translateY(-50%);
    color: var(--text-dim);
    font-size: 11px;
    line-height: 1.45;
    pointer-events: none;
  }
  .moon-label b {
    display: block;
    color: var(--text);
    font-size: 12px;
    font-weight: 600;
  }
  .tip {
    position: absolute;
    z-index: 2;
    width: max-content;
    max-width: calc(100% - 16px);
    padding: 8px 11px;
    transform: translate(-50%, -100%);
    border-radius: var(--r-sm);
    background: var(--surface0);
    box-shadow: var(--glass-shadow);
    color: var(--text-muted);
    font-size: 12px;
    line-height: 1.45;
    pointer-events: none;
  }
  .tip b {
    display: block;
    color: var(--text);
    font-size: 14px;
  }

  @media (min-width: 900px) {
    [data-size='hero'][data-flip='right'] .column {
      grid-template: 'aside eyebrow image' auto 'aside main image' 1fr / auto minmax(0, 1fr) auto;
      text-align: right;
    }
    [data-size='hero'][data-flip='right'] .aside {
      align-items: flex-start;
      margin: 0 24px 0 0;
    }
    [data-size='hero'][data-flip='right'] :is(h1, .sentence, .meta),
    [data-size='hero'][data-flip='right'] .more > :global(*) {
      margin-left: auto;
    }
  }

  /* The tools share a row with the eyebrow only, so that the headline has the whole width.
     A side block is taller than that row and would push the headline down. */
  @media (min-width: 900px) and (max-width: 1180px) {
    .column:not(.beside) {
      grid-template: 'image eyebrow aside' auto 'image main main' 1fr / auto minmax(0, 1fr) auto;
    }
    [data-size='hero'][data-flip='right'] .column {
      grid-template: 'aside eyebrow image' auto 'main main image' 1fr / auto minmax(0, 1fr) auto;
    }
  }

  @media (max-width: 899px) {
    .column {
      grid-template: 'image' 'eyebrow' 'main' 'aside' / minmax(0, 1fr);
      padding: 20px 18px 0;
    }
    [data-size='small'] .column {
      padding-bottom: 108px;
    }
    .image {
      margin: 0 0 12px;
    }
    .aside {
      align-items: flex-start;
      margin: 12px 0 0;
    }
    .statement,
    [data-size='hero'] .statement {
      --largest: 84px;
      font-size: 16px;
      white-space: normal;
    }
    .number {
      font-size: min(var(--largest), 100cqw / (var(--glyphs) * 0.55));
    }
    .name {
      --largest: 52px;
    }
    .sentence {
      font-size: 17px;
    }
    .meta {
      font-size: 12px;
    }
    [data-size='hero'] .ridge {
      position: relative;
      margin-top: 6px;
      touch-action: pan-y;
    }
  }
</style>
