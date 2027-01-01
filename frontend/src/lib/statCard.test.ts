import { describe, expect, it, vi } from 'vitest';
import { CARD_H, CARD_PALETTES, CARD_W, drawStatCard } from './statCard';
import { contrast } from '#lib/test/contrast.ts';

function mockCtx() {
  const texts: string[] = [];
  const ctx = {
    fillStyle: '',
    font: '',
    textBaseline: 'top',
    fillRect: vi.fn(),
    beginPath: vi.fn(),
    moveTo: vi.fn(),
    lineTo: vi.fn(),
    quadraticCurveTo: vi.fn(),
    closePath: vi.fn(),
    fill: vi.fn(),
    measureText: (t: string) => ({ width: t.length * 10 }),
    fillText: vi.fn((t: string) => texts.push(t))
  } as unknown as CanvasRenderingContext2D;
  return { ctx, texts };
}

describe('drawStatCard', () => {
  it('draws summary card metrics and top artists', () => {
    const { ctx, texts } = mockCtx();
    drawStatCard(
      ctx,
      {
        kind: 'summary',
        title: 'Last 30 days',
        subtitle: 'Listening summary',
        listens: 1234,
        seconds: 7200,
        artists: 88,
        tracks: 320,
        topArtists: [{ name: 'Kavinsky', count: 42 }]
      },
      'mocha'
    );
    expect(ctx.fillRect).toHaveBeenCalledWith(0, 0, CARD_W, CARD_H);
    expect(texts).toContain('1,234');
    expect(texts).toContain('1. Kavinsky');
    expect(texts).toContain('tidalwave');
  });

  it('draws compare card overlap and shared artists in latte palette', () => {
    const { ctx, texts } = mockCtx();
    drawStatCard(
      ctx,
      {
        kind: 'compare',
        title: 'You and bob',
        subtitle: 'Last 30 days',
        partner: 'bob',
        overlap: 0.64,
        yourListens: 500,
        partnerListens: 420,
        sharedArtists: 19,
        topShared: [{ name: 'Daft Punk', you: 30, partner: 25 }]
      },
      'latte'
    );
    expect(texts).toContain('64%');
    expect(texts).toContain('19 shared artists');
    expect(texts).toContain('Daft Punk');
  });
});

describe.each(['mocha', 'latte'] as const)('the %s card', (flavor) => {
  const palette = CARD_PALETTES[flavor];
  type Name = keyof typeof palette;
  const check = (fores: Name[], grounds: Name[], least: number) => {
    for (const fore of fores) {
      for (const ground of grounds) {
        const ratio = contrast(palette[fore], palette[ground]);
        expect.soft(ratio, `${fore} on ${ground}`).toBeGreaterThanOrEqual(least);
      }
    }
  };

  // dim is never drawn on surface
  it('keeps text at 4.5:1 or better', () => {
    check(['text', 'muted', 'dim'], ['bg', 'panel'], 4.5);
    check(['text', 'muted', 'accent'], ['surface'], 4.5);
  });

  it('keeps the bars at 3:1 or better', () => check(['accent', 'secondary'], ['surface'], 3));
});
