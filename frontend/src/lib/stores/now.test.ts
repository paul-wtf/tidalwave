import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { now, refreshNow } from './now';

const START = new Date('2026-12-25T12:00:00Z');
const after = (ms: number) => new Date(START.getTime() + ms);

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(START);
});
afterEach(() => vi.useRealTimers());

function record() {
  const seen: Date[] = [];
  const stop = now.subscribe((d) => seen.push(d));
  return { seen, stop };
}

describe('now', () => {
  it('takes the current time when the first subscriber arrives', () => {
    expect(get(now)).toEqual(START);
    vi.advanceTimersByTime(5_000);
    expect(get(now)).toEqual(after(5_000));
  });

  it('stands still for later subscribers', () => {
    const first = record();
    vi.advanceTimersByTime(3_600_000);
    expect(get(now)).toEqual(START);
    first.stop();
  });

  it('moves on refresh only once it is 60 seconds old', () => {
    const { seen, stop } = record();
    vi.advanceTimersByTime(59_999);
    refreshNow();
    expect(seen).toEqual([START]);
    vi.advanceTimersByTime(1);
    refreshNow();
    expect(seen).toEqual([START, after(60_000)]);
    stop();
  });
});
