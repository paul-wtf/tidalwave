import { describe, expect, it } from 'vitest';
import { OPEN, nextFold } from './fold';

const WINDOW = 800;
const PAGE = 2800;
const END = PAGE - WINDOW;

function scroll(positions: number[], page = PAGE) {
  let fold = OPEN;
  return positions.map((y) => (fold = nextFold(fold, y, page, WINDOW)).folded);
}

describe('nextFold', () => {
  it('folds 24 px down and unfolds 24 px up', () => {
    expect(scroll([23, 24, 500, 477, 476])).toEqual([false, true, true, true, false]);
  });

  it('counts from the last turn, not from where the strip folded', () => {
    expect(scroll([300, 276, 260, 283, 284])).toEqual([true, false, false, false, true]);
  });

  it('adds up small steps', () => {
    expect(scroll([10, 20, 30])).toEqual([false, false, true]);
  });

  it('unfolds at the top of the page, however short the way was', () => {
    expect(scroll([24, 0])).toEqual([true, false]);
  });

  it('ignores the bounce above the top', () => {
    expect(scroll([-80, -40, -10, 0, 10])).toEqual([false, false, false, false, false]);
  });

  it('stays folded through the bounce below the end', () => {
    expect(scroll([1900, END, END + 90, END + 40, END])).toEqual([true, true, true, true, true]);
  });

  it('stays folded when the window gets taller at the end of the page', () => {
    const atEnd = nextFold(nextFold(OPEN, 1000, PAGE, WINDOW), END, PAGE, WINDOW);
    const taller = nextFold(atEnd, END - 80, PAGE, WINDOW + 80);
    expect(taller.folded).toBe(true);
    expect(nextFold(taller, END - 104, PAGE, WINDOW + 80).folded).toBe(false);
  });

  it('keeps its state when content above changes its height and moves the position', () => {
    const folded = nextFold(OPEN, 300, PAGE, WINDOW);
    const shifted = nextFold(folded, 269, PAGE - 31, WINDOW);
    expect(shifted.folded).toBe(true);
    expect(nextFold(shifted, 245, PAGE - 31, WINDOW).folded).toBe(false);
  });

  it('never folds on a page that hardly scrolls', () => {
    expect(scroll([20, 60, 20], WINDOW + 20)).toEqual([false, false, false]);
  });
});
