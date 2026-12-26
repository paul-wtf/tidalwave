import { writable } from 'svelte/store';
import { api, type Me } from '#lib/api/client.ts';

/** `failed`: the sign-in could not be checked, and `user` is what was known before. */
export interface AuthState { user: Me | null; loading: boolean; failed?: boolean; }

export const auth = writable<AuthState>({ user: null, loading: true });

export async function logout(): Promise<void> {
  await api.logout();
  auth.set({ user: null, loading: false });
}

export async function loadMe(): Promise<void> {
  auth.update((s) => ({ ...s, loading: true, failed: false }));
  let user: Me | null;
  try {
    user = await api.me();
  } catch {
    auth.update((s) => ({ ...s, loading: false, failed: true }));
    return;
  }
  if (user && user.timezone == null) {
    try {
      user = await api.updateMe({ timezone: Intl.DateTimeFormat().resolvedOptions().timeZone });
    } catch {
      // the backend treats a missing timezone as UTC
    }
  }
  auth.set({ user, loading: false });
}
