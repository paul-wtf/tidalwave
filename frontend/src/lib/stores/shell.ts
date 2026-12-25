import { readable, writable } from 'svelte/store';
import type { Span } from '#lib/days.ts';

export const PHONE = '(max-width: 899px)';

export const phone = readable(false, (set) => {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
  const query = window.matchMedia(PHONE);
  set(query.matches);
  const update = (e: MediaQueryListEvent) => set(e.matches);
  query.addEventListener?.('change', update);
  return () => query.removeEventListener?.('change', update);
});

export const shareOpen = writable(false);
export const accountOpen = writable(false);
export const selectedSpan = writable<{ span: Span; today: string } | null>(null);
