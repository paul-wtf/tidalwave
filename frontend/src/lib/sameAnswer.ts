/**
 * Keeps the last answer, arrived or on its way, for as long as the key stays the same. The history can
 * change the bucket of a range after the page has asked: only what follows the bucket is asked again.
 * The parts of a key are compared by identity, because rangeQuery and sharedQuery hand out a new params
 * object when the same params ask for other data.
 */
export function sameAnswer<T>(): (key: unknown[], ask: () => Promise<T>) => Promise<T> {
  let last: { key: unknown[]; answer: Promise<T> } | null = null;
  return (key, ask) => {
    if (last?.key.length === key.length && last.key.every((part, i) => part === key[i])) return last.answer;
    const mine = { key, answer: ask() };
    last = mine;
    mine.answer.catch(() => {
      if (last === mine) last = null;
    });
    return mine.answer;
  };
}
