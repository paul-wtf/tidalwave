import { describe, it, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { loadDetail, type DetailState } from './detailLoader';
import { ApiError } from './api/client';
import { auth } from './stores/auth';
import { stubDeferredFetch } from './test/deferredFetch';
import { mockApi } from './test/mockApi';

const ME = { username: 'paul', is_admin: false, timezone: 'UTC' };
const refused = () => Promise.reject(new ApiError(401, '/stats/summary'));
const settle = () => new Promise((r) => setTimeout(r, 20));

function load(shared = false) {
  const states: DetailState[] = [];
  const stop = loadDetail(shared, refused, () => {}, (s) => states.push(s));
  return { states, stop };
}

describe('loadDetail after a 401', () => {
  beforeEach(() => auth.set({ user: ME as never, loading: false }));

  it('reports an error when the sign-in still holds', async () => {
    mockApi({ '/auth/me': ME });
    const { states } = load();
    await vi.waitFor(() => expect(states).toEqual(['error']));
  });

  it('reports an error when the sign-in cannot be checked', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
    const { states } = load();
    await vi.waitFor(() => expect(states).toEqual(['error']));
  });

  it('leaves a lost sign-in to the layout', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 401 })));
    const { states } = load();
    await vi.waitFor(() => expect(get(auth).user).toBeNull());
    await settle();
    expect(states).toEqual([]);
  });

  it('says nothing for a load that was dropped while the sign-in was checked', async () => {
    const { release } = stubDeferredFetch(() => ME, () => true);
    const { states, stop } = load();
    await vi.waitFor(() => expect(fetch).toHaveBeenCalled());
    stop();
    release();
    await settle();
    expect(states).toEqual([]);
  });
});
