type Ask<P, D> = (position: P) => Promise<D>;

/** A block with a switch that loads the block alone, between the loads of the whole page. */
export class SwitchedBlock<P, D> {
  /** Null until the first load; the position always belongs to the data. */
  shown = $state.raw<{ position: P; data: D } | null>(null);
  /** The position the next load of the page has to ask for. */
  wanted: P;
  #ask: Ask<P, D> | null = null;
  #call = 0;

  constructor(position: P) {
    this.wanted = position;
  }

  /** Takes what the page has loaded; `ask` gets the block again for the same range. */
  take(position: P, data: D, ask: Ask<P, D>): void {
    this.#call++;
    this.#ask = ask;
    this.shown = { position, data };
    if (this.wanted !== position) void this.choose(this.wanted);
  }

  async choose(position: P): Promise<void> {
    if (!this.shown || !this.#ask) return;
    const call = ++this.#call;
    this.wanted = position;
    if (position === this.shown.position) return;
    try {
      const data = await this.#ask(position);
      if (call === this.#call) this.shown = { position, data };
    } catch {
      if (call === this.#call) this.wanted = this.shown.position;
    }
  }
}
