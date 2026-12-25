import { readable, type Readable } from 'svelte/store';

export function onChange<T>(source: Readable<{ key: unknown[]; value: T }>): Readable<T> {
  return readable<T>(undefined, (set) => {
    let last: string | undefined;
    return source.subscribe(({ key, value }) => {
      const next = JSON.stringify(key);
      if (next === last) return;
      last = next;
      set(value);
    });
  });
}
