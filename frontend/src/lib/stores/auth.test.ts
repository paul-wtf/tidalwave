import { describe, it, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';
import { auth, loadMe } from './auth';
import { api } from '#lib/api/client.ts';

const ME = {
  username: 'alice', is_admin: true, timezone: null, tidal_user_id: '42'
};

describe('auth store', () => {
  beforeEach(() => { auth.set({ user: null, loading: false }); });

  it('loadMe populates the user when logged in', async () => {
    vi.spyOn(api, 'me').mockResolvedValue({ ...ME, timezone: 'UTC' });
    await loadMe();
    expect(get(auth).user).toEqual({ ...ME, timezone: 'UTC' });
    expect(get(auth).loading).toBe(false);
  });

  it('loadMe leaves user null when anonymous', async () => {
    vi.spyOn(api, 'me').mockResolvedValue(null);
    await loadMe();
    expect(get(auth).user).toBeNull();
    expect(get(auth).failed).toBeFalsy();
  });

  it('loadMe stops loading and says so when the sign-in cannot be checked, until it can', async () => {
    const me = vi.spyOn(api, 'me').mockRejectedValue(new TypeError('Failed to fetch'));
    await loadMe();
    expect(get(auth)).toEqual({ user: null, loading: false, failed: true });
    me.mockResolvedValue({ ...ME, timezone: 'UTC' });
    const again = loadMe();
    expect(get(auth)).toMatchObject({ loading: true, failed: false });
    await again;
    expect(get(auth)).toEqual({ user: { ...ME, timezone: 'UTC' }, loading: false });
  });

  it('loadMe keeps the user it knows when the sign-in cannot be checked', async () => {
    auth.set({ user: ME, loading: false });
    vi.spyOn(api, 'me').mockRejectedValue(new TypeError('Failed to fetch'));
    await loadMe();
    expect(get(auth)).toMatchObject({ user: ME, loading: false });
  });
});

describe('loadMe timezone sync', () => {
  it('stores the browser timezone once when the profile has none', async () => {
    vi.spyOn(api, 'me').mockResolvedValue(ME);
    const update = vi.spyOn(api, 'updateMe').mockResolvedValue({ ...ME, timezone: 'Europe/Berlin' });
    await loadMe();
    expect(update).toHaveBeenCalledWith({ timezone: Intl.DateTimeFormat().resolvedOptions().timeZone });
    expect(get(auth).user?.timezone).toBe('Europe/Berlin');
  });

  it('does not update when a timezone is set', async () => {
    vi.spyOn(api, 'me').mockResolvedValue({ ...ME, timezone: 'UTC' });
    const update = vi.spyOn(api, 'updateMe').mockResolvedValue(ME);
    update.mockClear();
    await loadMe();
    expect(update).not.toHaveBeenCalled();
  });

  it('a rejected updateMe still finishes loading with the user set', async () => {
    vi.spyOn(api, 'me').mockResolvedValue(ME);
    vi.spyOn(api, 'updateMe').mockRejectedValue(new Error('boom'));
    await loadMe();
    expect(get(auth).user).toEqual(ME);
    expect(get(auth).loading).toBe(false);
  });
});
