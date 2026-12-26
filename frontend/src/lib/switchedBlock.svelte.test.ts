import { describe, expect, it } from 'vitest';
import { SwitchedBlock } from '#lib/switchedBlock.svelte.ts';

describe('SwitchedBlock', () => {
  it('lets only a choice change the wanted position', () => {
    const block = new SwitchedBlock<string, number>('listens');
    expect(() => Object.assign(block, { wanted: 'time' })).toThrow(TypeError);
    expect(block.wanted).toBe('listens');
    block.choose('time');
    expect(block.wanted).toBe('time');
  });
});
