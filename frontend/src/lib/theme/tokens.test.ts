import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { contrast } from '#lib/test/contrast.ts';

const tokens = readFileSync('src/lib/theme/tokens.css', 'utf8');
const latteAt = tokens.indexOf(":root[data-theme='latte'] {");
const blocks = { mocha: tokens.slice(0, latteAt), latte: tokens.slice(latteAt) };

function hex(block: string, name: string): string {
  const value = block.match(new RegExp(`\\s${name}: ([^;]+);`))?.[1];
  if (!value) throw new Error(`${name} is not defined`);
  return value.startsWith('var(') ? hex(block, value.slice(4, -1)) : value;
}

const EVERY_SURFACE = [
  '--crust', '--mantle', '--base', '--surface0', '--ground', '--hero-top', '--hero-bottom'
];

const TEXT: Array<[text: string, surfaces: string[]]> = [
  ['--text', EVERY_SURFACE],
  ['--text-muted', EVERY_SURFACE],
  ['--accent-text', EVERY_SURFACE],
  ['--overlay2', ['--mantle', '--base', '--ground']],
  ['--subtext1', ['--surface1']],
  ['--success-text', ['--hero-top', '--hero-bottom']],
  ['--error-text', ['--base', '--surface0', '--ground', '--hero-top', '--hero-bottom']],
  ['--accent-contrast', ['--accent', '--accent-text', '--error', '--glow']],
  ['--area-text', ['--area']]
];

const SHAPES: Array<[shape: string, grounds: string[]]> = [
  ['--accent', ['--base', '--ground', '--surface0', '--hero-top', '--hero-bottom']],
  ['--glow', ['--base', '--ground', '--surface0', '--hero-top', '--hero-bottom']],
  ['--area', ['--ground']]
];

describe.each(['mocha', 'latte'] as const)('the %s tokens', (theme) => {
  const check = (pairs: typeof TEXT, least: number) => {
    for (const [fore, grounds] of pairs) {
      for (const ground of grounds) {
        const ratio = contrast(hex(blocks[theme], fore), hex(blocks[theme], ground));
        expect.soft(ratio, `${fore} on ${ground}`).toBeGreaterThanOrEqual(least);
      }
    }
  };

  it('keep text at 4.5:1 or better', () => check(TEXT, 4.5));

  it('keep parts of a graphic at 3:1 or better', () => check(SHAPES, 3));
});
