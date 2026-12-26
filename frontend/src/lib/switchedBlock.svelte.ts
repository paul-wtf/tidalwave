import { loadDetail } from '#lib/detailLoader.ts';

/** A block with a switch that loads the block alone, between the loads of the whole page. */
export class SwitchedBlock<P, D> {
  /** Null until the first load; the position always belongs to the data. */
  shown = $state.raw<{ position: P; data: D } | null>(null);
  #wanted: P;
  /** Asks for the block alone; null while the page loads, which only notes a chosen position. */
  #ask: ((position: P) => () => void) | null = null;
  #drop = () => {};

  constructor(position: P) {
    this.#wanted = position;
  }

  /** Starts a load of the page and returns the position to ask for. */
  begin(): P {
    this.#drop();
    this.#ask = null;
    return this.#wanted;
  }

  /** Takes what the page has loaded; `fetch` gets the block again for the same range. */
  take(position: P, data: D, shared: boolean, fetch: (position: P) => Promise<D>): void {
    this.shown = { position, data };
    this.#ask = (next) => loadDetail(
      shared,
      () => fetch(next),
      (answer) => (this.shown = { position: next, data: answer }),
      (state) => {
        if (state !== 'ok') this.#wanted = this.shown!.position;
      }
    );
    this.choose(this.#wanted);
  }

  choose(position: P): void {
    this.#wanted = position;
    if (!this.#ask) return;
    this.#drop();
    if (position !== this.shown?.position) this.#drop = this.#ask(position);
  }
}
