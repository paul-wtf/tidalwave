import { describe, it, expect, vi } from 'vitest';
import { sameAnswer } from './sameAnswer';

describe('sameAnswer', () => {
  const params = { start: '2026-12-01' };

  it('asks once for the same key, and again for another', async () => {
    const ask = vi.fn(async () => ask.mock.calls.length);
    const once = sameAnswer<number>();
    expect(await Promise.all([once([undefined, params], ask), once([undefined, params], ask)])).toEqual([1, 1]);
    expect(await once(['TOK', params], ask)).toBe(2);
    expect(await once([undefined, params], ask)).toBe(3);
  });

  it('takes equal params in a new object for a new request', async () => {
    const ask = vi.fn(async () => 1);
    const once = sameAnswer<number>();
    await once([params], ask);
    await once([{ ...params }], ask);
    expect(ask).toHaveBeenCalledTimes(2);
  });

  it('does not keep a failure', async () => {
    const once = sameAnswer<number>();
    await expect(once([params], () => Promise.reject(new Error('boom')))).rejects.toThrow('boom');
    expect(await once([params], async () => 1)).toBe(1);
  });
});
