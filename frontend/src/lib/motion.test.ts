import { afterEach, describe, expect, it, vi } from 'vitest';
import { prefersReducedMotion } from './motion';

const motion = (reduce: boolean) =>
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: reduce && query.includes('prefers-reduced-motion'), media: query
  }));

describe('prefersReducedMotion', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('reports the user preference', () => {
    motion(true);
    expect(prefersReducedMotion()).toBe(true);
    motion(false);
    expect(prefersReducedMotion()).toBe(false);
  });
});
