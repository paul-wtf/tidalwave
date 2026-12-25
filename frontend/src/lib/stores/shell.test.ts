import { afterEach, describe, expect, it, vi } from 'vitest';
import { PHONE, phone } from './shell';

describe('phone', () => {
  afterEach(() => vi.restoreAllMocks());

  it('follows the width below which the rail becomes a sheet', () => {
    let change = (_: { matches: boolean }) => {};
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
      matches: query === PHONE,
      addEventListener: (_: string, listener: typeof change) => (change = listener),
      removeEventListener: () => {}
    }) as unknown as MediaQueryList);

    const seen: boolean[] = [];
    const stop = phone.subscribe((value) => seen.push(value));
    change({ matches: false });
    stop();

    expect(PHONE).toBe('(max-width: 899px)');
    expect(seen).toEqual([true, false]);
  });
});
