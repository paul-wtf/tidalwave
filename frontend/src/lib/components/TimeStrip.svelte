<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import { clampSpan, diffDays, overlap, spanDays, type Span } from '#lib/days.ts';
  import type { HistoryState } from '#lib/stores/history.ts';
  import { PRESETS, type PresetKey } from '#lib/stores/range.ts';
  import {
    areaPath, ariaText, centreOn, centreView, dayAt, dayCount, dragSpan, followView, moveSpan,
    panView, smooth, spacedLabels, spanText, stripRow, windowBox, yearMarks
  } from '#lib/strip.ts';

  let {
    history, span, today, presets, active, lines, oncommit, onpreset, popover, folded = false, onunfold
  }: {
    history: HistoryState;
    span: Span | null;
    today: string;
    presets: PresetKey[];
    active: PresetKey | null;
    lines: [string, string];
    oncommit: (span: Span) => void;
    onpreset: (key: PresetKey) => void;
    popover: Snippet<[() => void]>;
    folded?: boolean;
    onunfold?: () => void;
  } = $props();

  type Row = 'history' | 'strip';
  type Drag = {
    row: Row; pointer: number; startX: number; x: number; moved: boolean; sel: Span; view: Span;
    viewBefore: Span;
  };

  const HISTORY_H = 18;
  const YEAR_PAD = 5;
  const AREA_H = 36;
  const PAN_ZONE = 18;
  const PAN_MS = 40;
  const DRAG_THRESHOLD = 4;
  const KEY_COMMIT_MS = 250;
  const MAX_POINTS = 300;

  let width = $state(0);
  let track: HTMLDivElement | undefined = $state();
  let handle: HTMLDivElement | undefined = $state();
  let readout: HTMLButtonElement | undefined = $state();
  let readoutBox: HTMLDivElement | undefined = $state();
  let open = $state(false);
  let draft = $state.raw<Span | null>(null);
  let view = $state.raw<Span | null>(null);
  let drag = $state.raw<Drag | null>(null);
  let keyTimer: ReturnType<typeof setTimeout> | undefined;
  let panTimer: ReturnType<typeof setInterval> | undefined;

  const bounds = $derived(history.state === 'ready' ? history.span : null);
  const counts = $derived(history.state === 'ready' ? history.counts : [0]);
  const start = $derived(bounds && span ? overlap(span, bounds) ?? span : null);
  const shown = $derived(start && (draft ?? start));
  const empty = $derived(history.state === 'empty');
  const text = $derived(
    empty ? ['No listens yet']
    : draft ? [spanText(draft, today), `${dayCount(spanDays(draft))} selected`]
    : lines
  );

  const max = $derived(smooth(counts, 2).reduce((most, count) => Math.max(most, count), 0));
  const step = (days: number) => Math.ceil(days / MAX_POINTS);
  const viewStart = $derived(bounds && view ? diffDays(bounds.from, view.from) : 0);
  const viewDays = $derived(view ? spanDays(view) : counts.length);
  const viewStep = $derived(step(viewDays));
  const historyArea = $derived(areaPath(counts, step(counts.length), max, HISTORY_H));
  const viewArea = $derived(areaPath(counts, viewStep, max, AREA_H));
  const drawn = $derived(bounds && shown ? overlap(shown, bounds) : null);
  const box = $derived(drawn && view ? windowBox(drawn, width, view) : null);
  /** Null when the strip shows the whole history, which the row above would only repeat. */
  const bracket = $derived(
    viewDays < counts.length
      ? { left: (viewStart / counts.length) * 100, width: (viewDays / counts.length) * 100 }
      : null
  );
  const marks = $derived(
    bounds && bracket ? spacedLabels(yearMarks(bounds), width, bounds, YEAR_PAD) : []
  );

  const given = $derived(
    bounds && span ? [bounds.from, bounds.to, span.from, span.to].join() : ''
  );

  $effect.pre(() => {
    void given;
    return drop;
  });

  $effect.pre(() => {
    if (folded && drag) cancel();
  });

  $effect.pre(() => {
    view = bounds && shown ? followView(untrack(() => view), shown, bounds) : bounds;
  });

  function stopTimers() {
    clearTimeout(keyTimer);
    clearInterval(panTimer);
  }

  function drop() {
    stopTimers();
    drag = null;
    draft = null;
  }

  function cancel() {
    if (drag) view = drag.viewBefore;
    drop();
  }

  function commit() {
    const next = draft;
    drop();
    if (next) oncommit(next);
  }

  function propose(next: Span) {
    draft = next.from === start?.from && next.to === start.to ? null : next;
  }

  function preset(key: PresetKey) {
    drop();
    onpreset(key);
  }

  function onkeydown(e: KeyboardEvent) {
    if (drag || !bounds || !shown || e.altKey || e.ctrlKey || e.metaKey) return;
    const days = e.shiftKey ? spanDays(shown) : 1;
    const whole = spanDays(bounds);
    const deltas: Record<string, number> = {
      ArrowLeft: -days, ArrowRight: days, Home: -whole, End: whole
    };
    if (!Object.hasOwn(deltas, e.key)) return;
    e.preventDefault();
    propose(moveSpan(shown, deltas[e.key], bounds));
    clearTimeout(keyTimer);
    keyTimer = setTimeout(commit, KEY_COMMIT_MS);
  }

  function trackX(e: PointerEvent): number {
    return e.clientX - (track?.getBoundingClientRect().left ?? 0);
  }

  function jump(x: number) {
    if (!bounds || !shown || !view) return;
    propose(centreOn(dayAt(x, width, bounds), spanDays(shown), bounds));
    view = centreView(shown, spanDays(view), bounds);
  }

  function follow() {
    if (!drag || !view) return;
    propose(dragSpan(drag.sel, drag.view, view, drag.x - drag.startX, width));
  }

  function pan() {
    if (!drag?.moved || !view || !bounds) return;
    const direction = drag.x < PAN_ZONE ? -1 : drag.x > width - PAN_ZONE ? 1 : 0;
    if (!direction) return;
    view = panView(view, direction, bounds);
    follow();
  }

  function grab(e: PointerEvent, row: Row) {
    if (drag || e.button !== 0 || !bounds || !shown || !view) return;
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    stopTimers();
    const x = trackX(e);
    const viewBefore = view;
    if (row === 'history') {
      jump(x);
    } else if (!handle?.contains(e.target as Node)) {
      propose(centreOn(dayAt(x, width, view), spanDays(shown), bounds));
      view = followView(view, shown, bounds);
    }
    drag = { row, pointer: e.pointerId, startX: x, x, moved: false, sel: shown, view, viewBefore };
    if (row === 'strip') panTimer = setInterval(pan, PAN_MS);
  }

  function onpointermove(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.pointer) return;
    const x = trackX(e);
    if (!drag.moved && Math.abs(x - drag.startX) < DRAG_THRESHOLD) return;
    drag.x = x;
    drag.moved = true;
    if (drag.row === 'history') jump(x);
    else follow();
  }

  function onpointerup(e: PointerEvent) {
    if (e.pointerId === drag?.pointer) commit();
  }

  function onpointercancel(e: PointerEvent) {
    if (e.pointerId === drag?.pointer) cancel();
  }

  function close() {
    open = false;
    readout?.focus();
  }

  function onWindowClick(e: MouseEvent) {
    if (open && readoutBox && !e.composedPath().includes(readoutBox)) open = false;
  }

  function onWindowKey(e: KeyboardEvent) {
    if (open && e.key === 'Escape') close();
  }
</script>

<svelte:window onclick={onWindowClick} onkeydown={onWindowKey} />

<!-- Scrolling up unfolds the strip as well, so the tap needs no key of its own. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<section class="tide" aria-label="Time range" onclick={() => folded && onunfold?.()}>
  <div class="presets">
    {#each PRESETS.filter((p) => presets.includes(p.key)) as p (p.key)}
      <button type="button" aria-pressed={!draft && active === p.key} disabled={empty} onclick={() => preset(p.key)}>
        {p.label}
      </button>
    {/each}
  </div>

  {#if !folded}
    <div class="track" class:grabbing={drag} bind:this={track} bind:clientWidth={width}>
      {#if bracket}
        <div
          class="history"
          aria-hidden="true"
          onpointerdown={(e) => grab(e, 'history')}
          {onpointermove}
          {onpointerup}
          {onpointercancel}
        >
          <svg viewBox="0 0 {counts.length} {HISTORY_H}" preserveAspectRatio="none">
            <path d={historyArea} />
          </svg>
          {#each marks as mark (mark.day)}
            <span class:before={mark.before} style:left="{mark.x}px">{mark.text}</span>
          {/each}
          <i class="bracket" style:left="{bracket.left}%" style:width="{bracket.width}%"></i>
        </div>
        <svg class="funnel" viewBox="0 0 100 7" preserveAspectRatio="none" aria-hidden="true">
          <polygon points="{bracket.left},0 {bracket.left + bracket.width},0 100,7 0,7" />
        </svg>
      {/if}
      <div
        class="strip"
        role="presentation"
        onpointerdown={(e) => grab(e, 'strip')}
        {onpointermove}
        {onpointerup}
        {onpointercancel}
      >
        <svg viewBox="{viewStart} 0 {viewDays} {AREA_H}" preserveAspectRatio="none" aria-hidden="true">
          <path d={viewArea} />
        </svg>
        <div class="labels" aria-hidden="true">
          {#if view}
            {#each stripRow(view, width, marks) as label (label.day)}
              <span class:year={label.year} class:before={label.before} style:left="{label.x}px">{label.text}</span>
            {/each}
          {/if}
        </div>
        {#if bounds && span && shown}
          <div
            class="window"
            class:narrow={box && box.width < 24}
            class:outside={!box}
            role="slider"
            aria-label="Selected range"
            tabindex="0"
            aria-valuemin="0"
            aria-valuemax={counts.length - 1}
            aria-valuenow={diffDays(bounds.from, clampSpan(shown, bounds).from)}
            aria-valuetext={ariaText(draft ?? span, today)}
            style:left={box ? `${box.left}px` : '0'}
            style:width={box ? `${box.width}px` : '100%'}
            bind:this={handle}
            {onkeydown}
          ></div>
        {/if}
      </div>
    </div>
  {/if}

  <div class="readout" bind:this={readoutBox}>
    <button
      type="button"
      aria-haspopup="dialog"
      aria-expanded={open}
      disabled={empty}
      bind:this={readout}
      onclick={() => (open = !open)}
    >
      <b>{text[0]}</b>
      {#if text[1]}<span>{text[1]}</span>{/if}
    </button>
    {#if open}
      <div
        class="popover"
        role="dialog"
        aria-label="Range"
        tabindex="-1"
        {@attach (node) => node.focus({ preventScroll: true })}
      >
        {@render popover(close)}
      </div>
    {/if}
  </div>
</section>

<style>
  .tide {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) 232px;
    gap: 20px;
    align-items: center;
    height: 100%;
    padding: 0 8px 0 18px;
    background: var(--mantle);
    font-family: var(--font-mono);
  }
  button {
    border: 0;
    border-radius: var(--r-xs);
    background: transparent;
    color: var(--text-muted);
    font: inherit;
    font-size: 12px;
    cursor: pointer;
  }
  button:hover:not(:disabled) {
    color: var(--text);
  }
  button:disabled {
    cursor: default;
  }
  .presets button:disabled {
    opacity: 0.5;
  }
  .presets {
    display: flex;
    gap: 3px;
  }
  .presets button {
    padding: 5px 9px;
    line-height: 1.4;
  }
  .presets button[aria-pressed='true'] {
    background: var(--surface0);
    color: var(--text);
  }

  /* As high as with the history row, so that the strip stays in place without it. */
  .track {
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    min-width: 0;
    height: 81px;
  }
  .history,
  .strip {
    position: relative;
    user-select: none;
    -webkit-user-select: none;
    touch-action: pan-y pinch-zoom;
    cursor: pointer;
  }
  .history {
    height: 18px;
  }
  .strip {
    height: 56px;
  }
  svg {
    display: block;
    width: 100%;
  }
  .history svg {
    height: 18px;
    fill: var(--surface0);
  }
  .strip svg {
    position: absolute;
    top: 2px;
    height: 36px;
    fill: var(--surface1);
  }
  .history span,
  .labels span {
    position: absolute;
    top: 0;
    white-space: nowrap;
    pointer-events: none;
  }
  .history span {
    padding-left: 5px;
    box-shadow: inset 1px 0 0 var(--surface1);
    font-size: 9.5px;
    line-height: 18px;
    color: var(--overlay2);
  }
  .track .before {
    transform: translateX(-100%);
  }
  .history .before {
    padding: 0 5px 0 0;
    box-shadow: 1px 0 0 var(--surface1);
  }
  .labels {
    position: absolute;
    inset: auto 0 0;
    height: 14px;
    font-size: 10px;
    line-height: 14px;
    color: var(--overlay0);
  }
  .labels .year {
    color: var(--subtext0);
  }
  :global(:root[data-theme='latte']) .labels span:not(.year) {
    color: var(--overlay2);
  }
  .bracket {
    position: absolute;
    inset-block: 0;
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 50%, transparent);
    pointer-events: none;
  }
  .funnel {
    height: 7px;
    fill: color-mix(in srgb, var(--accent) 12%, transparent);
  }
  .window {
    position: absolute;
    top: 0;
    height: 42px;
    border-radius: var(--r-xs);
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    box-shadow: inset 0 0 0 1.5px var(--accent);
    cursor: grab;
  }
  /* The smallest radius token would turn a narrow window into a pill. */
  .window.narrow {
    border-radius: 0;
  }
  /* Invisible, but the keyboard needs a slider, and its focus ring goes around the strip. */
  .window.outside {
    background: none;
    box-shadow: none;
    outline-offset: -2px;
    pointer-events: none;
  }
  .window:not(.outside)::before,
  .window:not(.outside)::after {
    content: '';
    position: absolute;
    top: 12px;
    width: 3px;
    height: 18px;
    background: var(--accent);
  }
  .window::before {
    left: 5px;
  }
  .window::after {
    right: 5px;
  }
  .grabbing * {
    cursor: grabbing;
  }

  .readout {
    min-width: 0;
  }
  .readout button {
    display: block;
    width: 100%;
    padding: 4px 6px;
    line-height: 1.4;
    text-align: right;
    white-space: nowrap;
  }
  .readout b,
  .readout span {
    display: block;
  }
  .readout b {
    font-size: 13.5px;
    color: var(--text);
  }
  .popover {
    position: absolute;
    right: calc(var(--viewport-right) + 8px);
    bottom: calc(100% + 8px);
    z-index: 70;
    width: 18rem;
    max-width: calc(100vw - 2rem);
    max-height: calc(100dvh - var(--viewport-top) - var(--strip-h) - 16px);
    overflow-y: auto;
    padding: 0.85rem;
    border-radius: var(--r-sm);
    background: var(--surface0);
    box-shadow: var(--glass-shadow);
  }

  @media (max-width: 899px) {
    .tide {
      grid-template-columns: auto minmax(0, 1fr);
      grid-template-rows: minmax(0, 1fr) auto;
      gap: 0 10px;
      padding: 0 14px;
    }
    .track {
      grid-area: 2 / 1 / 3 / 3;
    }
    .presets {
      gap: 2px;
    }
    .presets button {
      padding: 5px clamp(4px, 2vw, 8px);
    }
    .readout {
      grid-area: 1 / 2;
    }
    .readout button {
      padding: 0;
      line-height: 1.2;
      white-space: normal;
      text-wrap: balance;
    }
    .readout b {
      font-size: 12px;
    }
    .readout span {
      display: none;
    }
  }
</style>
