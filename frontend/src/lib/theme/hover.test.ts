import { readFileSync, readdirSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const DIR = 'src/lib/components';

describe('hover', () => {
  it.each(readdirSync(DIR).filter((file) => file.endsWith('.svelte')))(
    '%s underlines text that takes the accent color on hover',
    (file) => {
      const css = readFileSync(`${DIR}/${file}`, 'utf8').split('<style>')[1] ?? '';
      for (const [, selector, body] of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
        if (!selector.includes(':hover') || !/(^|[\s;])color: var\(--accent-text\)/.test(body)) continue;
        expect(body, selector.trim()).toContain('text-decoration: underline');
      }
    }
  );
});
