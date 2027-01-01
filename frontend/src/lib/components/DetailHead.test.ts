import { render, screen, waitFor } from '@testing-library/svelte';
import { createRawSnippet, tick, type ComponentProps } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { coverAccent, extractCoverColor } from '#lib/coverColor.ts';
import { config } from '#lib/stores/config.ts';
import { theme } from '#lib/stores/theme.ts';
import DetailHead from './DetailHead.svelte';

vi.mock('#lib/coverColor.ts', async (original) => ({
  ...(await original<typeof import('#lib/coverColor.ts')>()),
  extractCoverColor: vi.fn()
}));

type Props = ComponentProps<typeof DetailHead>;

const extract = vi.mocked(extractCoverColor);
const COLOR = { hue: 200, chroma: 0.1 };
const COVER = 'https://img.test/a.jpg';
const ARTIST: Props = {
  kind: 'artist',
  name: 'Daft Punk',
  image: COVER,
  query: 'Daft Punk',
  span: { from: '2026-11-27', to: '2026-12-26' },
  today: '2026-12-26',
  sentence: [{ text: '409 plays', strong: true }, { text: '.' }],
  first: '2024-03-03T12:00:00Z',
  last: '2026-12-26T12:00:00Z'
};
const html = (markup: string) => createRawSnippet(() => ({ render: () => markup }));

function draw(props: Partial<Props> = {}) {
  const view = render(DetailHead, { props: { ...ARTIST, ...props } });
  const one = (selector: string) => view.container.querySelector<HTMLElement>(selector);
  return { ...view, one, head: one('header')! };
}

beforeEach(() => {
  extract.mockReset();
  extract.mockResolvedValue(null);
  theme.set('mocha');
});
afterEach(() => config.set({ linkhopUrl: null }));

describe('DetailHead', () => {
  it('shows eyebrow, name, sentence and the dates', () => {
    const { one, head } = draw();
    expect(one('.eyebrow')).toHaveTextContent(/^artist · nov 27 – dec 26$/);
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(/^Daft Punk$/);
    expect(one('.sentence')).toHaveTextContent('409 plays.');
    expect(screen.getByText('first heard 3 Mar 2024 · last heard 26 Dec 2026')).toBeInTheDocument();
    expect(head.style.height).toBe('372px');
  });

  it('stacks note, tags, facts, dates and platform links below the sentence', () => {
    const { one } = draw({
      note: '3 listens without a known length',
      tags: html('<a href="/genre?genre=house">house</a>'),
      facts: html('<span>2001</span>')
    });
    const rows = [...one('.more')!.children].map((row) => row.textContent!.replace(/\s+/g, ' ').trim());
    expect(rows.slice(0, 4)).toEqual([
      '3 listens without a known length', 'house', '2001',
      'first heard 3 Mar 2024 · last heard 26 Dec 2026'
    ]);
    expect(rows).toHaveLength(5);
    expect(one('.more')!.lastElementChild!.querySelector('a[aria-label*="Spotify"]')).not.toBeNull();
  });

  it('leaves out the dates unless it knows both', () => {
    draw({ last: undefined });
    expect(screen.queryByText(/heard/)).toBeNull();
  });

  it('takes the dates of a share as wall-clock time', () => {
    draw({ first: '2024-03-03T23:30:00', last: '2026-12-26T23:30:00', tz: null });
    expect(screen.getByText('first heard 3 Mar 2024 · last heard 26 Dec 2026')).toBeInTheDocument();
  });

  it('searches the platforms for the query and hands linkhop the match', () => {
    config.set({ linkhopUrl: 'https://hop.test' });
    draw({ match: { type: 'artist', title: 'Daft Punk' } });
    expect(screen.getByRole('link', { name: 'Open “Daft Punk” on Spotify' }))
      .toHaveAttribute('href', 'https://open.spotify.com/search/Daft%20Punk');
    expect(screen.getByRole('link', { name: /with linkhop/ }))
      .toHaveAttribute('href', 'https://hop.test/match?type=artist&title=Daft+Punk');
  });

  it('has no platform links without a query', () => {
    draw({ kind: 'genre', name: 'house', image: undefined, query: undefined });
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('has no image column without an image', () => {
    for (const props of [{ image: null }, { kind: 'genre' as const, image: undefined }]) {
      const { one, unmount } = draw(props);
      expect(one('img')).toBeNull();
      expect(one('.image')).toBeNull();
      unmount();
    }
  });

  it('shows a plain cover of 136 px', () => {
    const { one } = draw();
    expect(one('.image img')).toHaveAttribute('src', COVER);
    expect(one('.image img')).toHaveAttribute('width', '136');
    expect(one('.image img')).not.toHaveAttribute('crossorigin');
  });

  it('sizes a long name down', () => {
    const size = (name: string) => {
      const { one, unmount } = draw({ name });
      const found = one('h1')!.style.getPropertyValue('--title-size');
      unmount();
      return found;
    };
    expect(size('x'.repeat(70))).toBe('40px');
    expect(size('Daft Punk')).toBe('84px');
  });

  it('lists the values of the ridge for screen readers', () => {
    draw({ series: [1, 2, 3], tip: (i) => ({ label: `day ${i}`, value: `${i} plays` }) });
    expect(screen.getAllByRole('listitem').map((li) => li.textContent))
      .toEqual(['day 0: 0 plays', 'day 1: 1 plays', 'day 2: 2 plays']);
  });
});

describe('the tint of DetailHead', () => {
  const accent = (head: HTMLElement) => head.style.getPropertyValue('--accent');

  it('takes the accent from the cover and follows the theme', async () => {
    extract.mockResolvedValue(COLOR);
    const { head } = draw();
    await waitFor(() => expect(accent(head)).toBe(coverAccent(COLOR, 'mocha')));
    expect(extract).toHaveBeenCalledWith(COVER);
    theme.set('latte');
    await waitFor(() => expect(accent(head)).toBe(coverAccent(COLOR, 'latte')));
  });

  it('keeps the accent of the page and the glow of the moon when the cover has no usable colour', async () => {
    const { head } = draw();
    await waitFor(() => expect(extract).toHaveBeenCalled());
    await extract.mock.results[0].value;
    await tick();
    expect(accent(head)).toBe('');
    expect(head.style.getPropertyValue('--glow')).toBe('');
  });

  it('does not look for a colour without a cover', () => {
    const { head } = draw({ image: null });
    expect(extract).not.toHaveBeenCalled();
    expect(accent(head)).toBe('');
  });

  it('drops the colour when the next page has no cover', async () => {
    extract.mockResolvedValue(COLOR);
    const { head, rerender } = draw();
    await waitFor(() => expect(accent(head)).not.toBe(''));
    await rerender({ image: null });
    expect(accent(head)).toBe('');
  });

  it('ignores a colour that arrives after the cover changed', async () => {
    let finishFirst!: (c: typeof COLOR) => void;
    extract.mockReturnValueOnce(new Promise((resolve) => (finishFirst = resolve)));
    const { head, rerender } = draw();
    await rerender({ image: 'https://img.test/b.jpg' });
    finishFirst(COLOR);
    await extract.mock.results[0].value;
    await tick();
    expect(accent(head)).toBe('');
  });
});
