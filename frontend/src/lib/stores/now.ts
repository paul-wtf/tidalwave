import { writable, type Readable } from 'svelte/store';

let taken = new Date();
const store = writable(taken, (set) => set((taken = new Date())));

export const now: Readable<Date> = { subscribe: store.subscribe };

export function refreshNow(): void {
  const current = new Date();
  // Without the minimum age, every navigation would move the last 24 hours and reload.
  if (current.getTime() - taken.getTime() >= 60_000) store.set((taken = current));
}
