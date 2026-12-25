import { clampSpan, localDate, spanDays, type Span } from '#lib/days.ts';
import type { HistoryState } from '#lib/stores/history.ts';
import {
  PRESETS, activePreset, presetSel, readoutLines, selectionSpan, type PresetKey, type RangeSel
} from '#lib/stores/range.ts';
import { dayCount, resizeSpan, spanText } from '#lib/strip.ts';

export type StripModel = {
  span: Span | null;
  presets: PresetKey[];
  active: PresetKey | null;
  lines: [string, string];
};

const BEFORE_ANY_LISTEN = '1970-01-01';

/** Up to today even when the loaded history still ends yesterday, because the requests do. */
function ownBounds(history: HistoryState, today: string): Span {
  return { from: history.state === 'ready' ? history.span.from : BEFORE_ANY_LISTEN, to: today };
}

function drawn(selected: Span | null, history: HistoryState): Span | null {
  return selected && history.state === 'ready' ? clampSpan(selected, history.span) : null;
}

export function ownStrip(sel: RangeSel, tz: string, now: Date, history: HistoryState): StripModel {
  const today = localDate(now, tz);
  const bounds = ownBounds(history, today);
  const selected = selectionSpan(sel, tz, now, bounds);
  const active = activePreset(sel);
  const [first, second] = readoutLines(sel, selected, today, bounds.from);
  return {
    span: drawn(selected, history),
    presets: PRESETS.map((p) => p.key),
    active,
    lines: [first, active === 'all' && history.state !== 'ready' ? '' : second]
  };
}

export function ownPreset(
  key: PresetKey, sel: RangeSel, tz: string, now: Date, history: HistoryState
): RangeSel {
  const today = localDate(now, tz);
  const bounds = ownBounds(history, today);
  return presetSel(key, clampSpan(selectionSpan(sel, tz, now, bounds), bounds), today, bounds);
}

/** What `sharedRange` holds for a span: nothing when the span is the whole scope. */
export function narrowed(span: Span, scope: Span | null): Span | null {
  return span.from === scope?.from && span.to === scope.to ? null : span;
}

export function sharedStrip(
  range: Span | null, scope: Span | null, today: string, history: HistoryState
): StripModel {
  const selected = range ?? scope;
  const whole = !range || !narrowed(range, scope);
  const length = scope ? spanDays(scope) : 0;
  return {
    span: drawn(selected, history),
    presets: PRESETS.filter((p) => p.days === null || p.days <= length).map((p) => p.key),
    active: whole ? 'all' : null,
    lines: selected
      ? [spanText(selected, today), whole ? 'Whole shared range' : `${dayCount(spanDays(selected))} selected`]
      : ['Whole shared range', '']
  };
}

export function sharedPreset(key: PresetKey, range: Span | null, scope: Span | null): Span | null {
  const days = PRESETS.find((p) => p.key === key)?.days;
  if (!days || !scope) return null;
  return narrowed(resizeSpan(range ?? scope, days, scope), scope);
}
