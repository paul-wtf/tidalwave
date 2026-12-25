import { readable, writable, type Readable } from 'svelte/store';
import { localDate } from '#lib/days.ts';

const MINUTE = 60_000;

let taken = new Date();
let zone: string | undefined;
const store = writable(taken, (set) => set((taken = new Date())));

export const now: Readable<Date> = { subscribe: store.subscribe };

function refreshIf(due: (current: Date) => boolean): void {
  const current = new Date();
  const newDay = zone !== undefined && localDate(current, zone) !== localDate(taken, zone);
  if (newDay || due(current)) store.set((taken = current));
}

export function refreshNow(): void {
  // Without the minimum age, every navigation would move the last 24 hours and reload.
  refreshIf((current) => current.getTime() - taken.getTime() >= MINUTE);
}

/** For relative times. `now` cannot tick, because it moves the last 24 hours and reloads the page. */
export const ticking = readable(taken, (set) => {
  set(new Date());
  const timer = setInterval(() => set(new Date()), MINUTE);
  return () => clearInterval(timer);
});

/** For code that only needs the right day: within a day, the time the page shows stays. */
export function refreshDay(): void {
  refreshIf(() => false);
}

/** Moves `now` on when the day changes in `tz`, until the returned function is called. */
export function followDay(tz: string): () => void {
  zone = tz;
  // A single timer for midnight would be late by the time the computer slept.
  const timer = setInterval(refreshDay, MINUTE);
  return () => {
    clearInterval(timer);
    zone = undefined;
  };
}
