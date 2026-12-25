import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { followDay, now, refreshDay, refreshNow, ticking } from './now';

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

it('ticking moves every minute, leaves now alone, and stops with its last subscriber', () => {
  const page = record();
  const seen: Date[] = [];
  const stop = ticking.subscribe((d) => seen.push(d));
  vi.advanceTimersByTime(120_000);
  expect(seen).toEqual([START, after(60_000), after(120_000)]);
  expect(page.seen).toEqual([START]);
  stop();
  page.stop();
  expect(vi.getTimerCount()).toBe(0);
});

describe('followDay', () => {
  const BEFORE_MIDNIGHT = new Date('2026-12-25T22:59:50Z');
  let leave: () => void;

  function follow(tz: string) {
    vi.setSystemTime(BEFORE_MIDNIGHT);
    const { seen, stop } = record();
    const unfollow = followDay(tz);
    leave = () => {
      unfollow();
      stop();
    };
    return { seen, unfollow };
  }

  afterEach(() => leave());

  it('moves once within a minute of local midnight, and not before', () => {
    const { seen } = follow('Europe/Berlin');
    vi.advanceTimersByTime(60_000);
    expect(seen).toEqual([BEFORE_MIDNIGHT, new Date('2026-12-25T23:00:50Z')]);
    vi.advanceTimersByTime(22 * 3_600_000);
    expect(seen).toHaveLength(2);
  });

  it('goes by the day of the given timezone', () => {
    const { seen } = follow('UTC');
    vi.advanceTimersByTime(3_600_000);
    expect(seen).toEqual([BEFORE_MIDNIGHT]);
    vi.advanceTimersByTime(60_000);
    expect(seen).toHaveLength(2);
  });

  it('catches up after the computer slept over midnight', () => {
    const { seen } = follow('Europe/Berlin');
    vi.setSystemTime(new Date('2026-12-27T08:00:00Z'));
    vi.advanceTimersByTime(60_000);
    expect(seen).toEqual([BEFORE_MIDNIGHT, new Date('2026-12-27T08:01:00Z')]);
  });

  it('lets a refresh through before the 60 seconds are over when the day has changed', () => {
    const { seen } = follow('Europe/Berlin');
    vi.advanceTimersByTime(9_999);
    refreshNow();
    refreshDay();
    expect(seen).toHaveLength(1);
    vi.advanceTimersByTime(1);
    refreshNow();
    expect(seen).toEqual([BEFORE_MIDNIGHT, new Date('2026-12-25T23:00:00Z')]);
  });

  it('refreshes for the day alone, however old the time is', () => {
    const { seen } = follow('UTC');
    vi.advanceTimersByTime(3_600_000);
    refreshDay();
    expect(seen).toHaveLength(1);
    vi.advanceTimersByTime(10_000);
    refreshDay();
    expect(seen).toHaveLength(2);
  });

  it('stops with the view', () => {
    const { seen, unfollow } = follow('Europe/Berlin');
    unfollow();
    expect(vi.getTimerCount()).toBe(0);
    vi.advanceTimersByTime(120_000);
    expect(seen).toHaveLength(1);
  });
});
