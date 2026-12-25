const FOLD_AFTER = 24;

/** `turn` is where the page last changed its direction while the strip was in this state. */
export type Fold = { folded: boolean; turn: number; pageHeight?: number };

export const OPEN: Fold = { folded: false, turn: 0 };

/** The strip after a page of `pageHeight` was scrolled to `y` in a window of `windowHeight`. */
export function nextFold(fold: Fold, y: number, pageHeight: number, windowHeight: number): Fold {
  const { folded, turn } = fold;
  const end = Math.max(pageHeight - windowHeight, 0);
  // iOS reports positions beyond both ends while the page bounces.
  const at = Math.min(Math.max(y, 0), end);
  if (at === 0) return OPEN;

  // The browser moves the position along when content above it changes its height, and at the
  // end when the page gets shorter or the window taller. None of that is scrolling.
  const resized = fold.pageHeight !== undefined && fold.pageHeight !== pageHeight;
  if (resized || (folded && at === end)) return { folded, turn: at, pageHeight };

  const from = folded ? Math.max(turn, at) : Math.min(turn, at);
  return Math.abs(at - from) >= FOLD_AFTER
    ? { folded: !folded, turn: at, pageHeight }
    : { folded, turn: from, pageHeight };
}
