import { readFileSync } from 'node:fs';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { createRawSnippet, tick, type ComponentProps } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { LATTE_TEXT_LIGHTNESS } from '#lib/coverColor.ts';
import { theme } from '#lib/stores/theme.ts';
import { contrast } from '#lib/test/contrast.ts';
import PageHead from './PageHead.svelte';

type Props = ComponentProps<typeof PageHead>;

// jsdom measures no width, so every head is drawn at the fallback of 1224 px.
const TEN = [2, 3, 4, 5, 9, 5, 4, 3, 2, 1];
const PEAK = { index: 4, label: 'Sat, Dec 12', text: 'busiest day · 103 songs' };
const HERO: Props = {
  size: 'hero', eyebrow: 'overview', statement: '1,237', unit: 'songs', series: TEN, marker: PEAK
};

function draw(props: Partial<Props>) {
  const view = render(PageHead, { props: { eyebrow: 'artists', ...props } });
  const all = (selector: string) => [...view.container.querySelectorAll(selector)];
  const one = (selector: string) => view.container.querySelector(selector);
  return { ...view, all, one, head: one('header.page-head') as HTMLElement };
}

const xs = (path: Element | null) =>
  (path?.getAttribute('d') ?? '').match(/[ML]([\d.]+),/g)?.map((x) => parseFloat(x.slice(1))) ?? [];

/** jsdom has no PointerEvent, and fireEvent.pointerMove drops the coordinates. */
function movePointer(target: Element, clientX: number, clientY: number) {
  return fireEvent(target, new MouseEvent('pointermove', { bubbles: true, clientX, clientY }));
}

const top = (path: Element) =>
  Math.min(...(path.getAttribute('d') ?? '').match(/,[\d.-]+/g)!.map((y) => parseFloat(y.slice(1))));

function onPhone() {
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: query.includes('max-width: 899px') }));
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  theme.set('mocha');
});

describe('PageHead', () => {
  it('a title head has text and no ridge', () => {
    const { head, one } = draw({ eyebrow: 'you', title: 'History' });
    expect(one('.eyebrow')).toHaveTextContent('you');
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(/^History$/);
    expect(one('svg')).toBeNull();
    expect(head.dataset.size).toBe('title');
    expect(head.style.height).toBe('');
  });

  it('a small head draws the ridge at its height', () => {
    const { head, one } = draw({ size: 'small', height: 350, series: [1, 5, 3, 8, 2] });
    expect(head.style.height).toBe('350px');
    expect(one('svg')).toHaveAttribute('aria-hidden', 'true');
    expect(one('path.front')?.getAttribute('d')).toMatch(/^M0,/);
  });

  it('applies the title size', () => {
    const name = () => screen.getByRole('heading', { level: 1 }).style;
    const { unmount } = draw({ size: 'small', title: 'Daft Punk', titleSize: 62 });
    expect(name().getPropertyValue('--title-size')).toBe('62px');
    unmount();
    draw({ size: 'small', title: 'Daft Punk' });
    expect(name().getPropertyValue('--title-size')).toBe('');
  });

  it('a small head keeps the full title at hand, because it cuts a long one', async () => {
    const { rerender } = draw({ size: 'small', title: 'Daft Punk' });
    expect(screen.getByRole('heading', { level: 1 })).toHaveAttribute('title', 'Daft Punk');
    await rerender({ size: 'title' });
    expect(screen.getByRole('heading', { level: 1 })).not.toHaveAttribute('title');
  });

  it.each([
    ['History', 7, 4],
    ['Daft Punk', 5, 5],
    ['Listening history', 9, 9],
    ['x'.repeat(70), 70, 35],
    ['x'.repeat(71), 71, 36],
    [`${'x'.repeat(35)} y`, 35, 19],
    [`a ${'x'.repeat(70)}`, 70, 70],
    [`${'x'.repeat(70)} a`, 70, 36],
    ['aaaa-bbbb', 5, 5],
    [`aaaa-${'x'.repeat(65)}`, 65, 65],
    ['', 1, 1]
  ])('holds %j in two lines of %i characters, or %i with a break inside a word', (title, whole, broken) => {
    draw({ title });
    const { style } = screen.getByRole('heading', { level: 1 });
    expect(style.getPropertyValue('--glyphs')).toBe(`${whole}`);
    expect(style.getPropertyValue('--broken-glyphs')).toBe(`${broken}`);
  });

  it('fewer than three values draw no ridge, no moon and no hover', async () => {
    const { head, one } = draw({
      ...HERO, series: [4, 9], marker: { ...PEAK, index: 1 }, tip: () => ({ label: 'a', value: 'b' })
    });
    await movePointer(head, 600, 300);
    expect(one('svg')).toBeNull();
    expect(one('.moon-label')).toBeNull();
    expect(one('.tip')).toBeNull();
  });

  it('the sentence marks values and links', () => {
    const { all } = draw({
      sentence: [
        { text: 'Mostly ' }, { text: 'Saturdays', strong: true }, { text: '. ' },
        { text: 'Aug 14', href: '/history?day=2026-08-14' }
      ]
    });
    expect(all('.sentence strong').map((s) => s.textContent)).toEqual(['Saturdays']);
    expect(screen.getByRole('link', { name: 'Aug 14' })).toHaveAttribute('href', '/history?day=2026-08-14');
    expect(all('.sentence')[0].textContent).toBe('Mostly Saturdays. Aug 14');
  });

  it('the meta line separates its items', () => {
    const { one } = draw({
      meta: [[{ text: '95', strong: true }, { text: ' artists' }], [{ text: '124', strong: true }, { text: ' albums' }]]
    });
    expect(one('.meta')?.textContent).toBe('95 artists · 124 albums');
  });

  it('marks parts that rise or fall', () => {
    const { one } = draw({
      sentence: [{ text: '+3', tone: 'up', strong: true }],
      meta: [[{ text: '+7 %', tone: 'up' }, { text: ' vs. previous' }], [{ text: '−2 %', tone: 'down' }]]
    });
    expect(one('.sentence strong.up')).toHaveTextContent('+3');
    expect(one('.meta .up')).toHaveTextContent(/^\+7 %$/);
    expect(one('.meta .down')).toHaveTextContent(/^−2 %$/);
    expect(one('.meta')?.textContent).toBe('+7 % vs. previous · −2 %');
  });

  it('the hero draws the periods behind and the moon', () => {
    const { all } = draw({ ...HERO, behind: [TEN, TEN] });
    expect(all('path.behind')).toHaveLength(2);
    expect(screen.getByText('Sat, Dec 12')).toBeInTheDocument();
    expect(screen.getByText('busiest day · 103 songs')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('1,237 songs');
  });

  it('periods behind span the width whatever their number of values', () => {
    const { all, one } = draw({ ...HERO, behind: [[1, 2, 3, 4], [5]] });
    for (const path of [one('path.front'), ...all('path.behind')]) {
      expect(Math.min(...xs(path))).toBe(0);
      expect(Math.max(...xs(path))).toBe(1224);
    }
  });

  it.each([{ max: 9 }, { max: undefined }])('a higher period behind stays in its swing with max $max', ({ max }) => {
    const { all } = draw({ ...HERO, max, behind: [TEN, TEN.map((v) => v * 10)] });
    const [far, near] = all('path.behind').map(top);
    expect(far).toBe(362 - 140);
    expect(near).toBeGreaterThan(398 - 190);
  });

  it('a period behind without values keeps its place', () => {
    const props = { ...HERO, series: [0, 0, 0, 9], behindLabel: 'previous 30 days' };
    const { all } = draw({ ...props, behind: [[], [0, 0, 0, 9]] });
    expect(all('path.behind')).toHaveLength(1);
    expect(all('path.behind.far')).toHaveLength(1);
    expect(screen.queryByText('previous 30 days')).toBeNull();
  });

  it('the moon label stays inside at both ends', () => {
    const label = (index: number) => {
      const { one, unmount } = draw({ ...HERO, marker: { ...PEAK, index } });
      const { classList, style } = one('.moon-label') as HTMLElement;
      const found = {
        start: classList.contains('start'), end: classList.contains('end'),
        left: parseFloat(style.left), right: parseFloat(style.right)
      };
      unmount();
      return found;
    };
    expect(label(0)).toMatchObject({ start: true, end: false, left: 38 });
    expect(label(9)).toMatchObject({ start: false, end: true, right: 38 });
    expect(label(4)).toMatchObject({ start: false, end: false, left: 582 });
  });

  it('the moon label turns away from a headline on the right', () => {
    const { one } = draw({ ...HERO, flip: 'right' });
    expect((one('.moon-label') as HTMLElement).style.right).toBe('718px');
  });

  it('the text ends before the moon, whatever side it is on', () => {
    const free = (props: Partial<Props>) => {
      const { one, unmount } = draw({ ...HERO, ...props });
      const px = parseFloat((one('.main') as HTMLElement).style.getPropertyValue('--free'));
      unmount();
      return px;
    };
    expect(free({})).toBe(544 - 22 - 16 - 44);
    expect(free({ flip: 'right' })).toBe(1224 - 544 - 22 - 16 - 44);
    expect(free({ marker: null })).toBeNaN();
  });

  it('a label between the moon and a long headline wraps', () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(690);
    const { one } = draw({
      ...HERO, statement: '1,234,567', flip: 'right', marker: { ...PEAK, index: 1 }
    });
    expect((one('.moon-label') as HTMLElement).style.maxWidth).toBe('110px');
  });

  it('flip and loading are reflected', () => {
    const { head } = draw({ ...HERO, flip: 'right', loading: true });
    expect(head.dataset.flip).toBe('right');
    expect(head).toHaveAttribute('aria-busy', 'true');
  });

  it('a series given while loading is drawn, with its moon and side', async () => {
    const { one, rerender } = draw(HERO);
    const before = one('path.front')?.getAttribute('d');
    const marker = { index: 1, label: 'Wed, Dec 9', text: 'busiest day · 5h 2m' };
    await rerender({ loading: true, series: [1, 9, 1, 1], marker, flip: 'right' });
    expect(one('.ridge')).toHaveClass('loading');
    expect(one('path.front')).not.toHaveAttribute('d', before);
    expect(one('.moon-label')).toHaveTextContent('Wed, Dec 9 busiest day · 5h 2m');
    expect(one('header')).toHaveAttribute('data-flip', 'right');
  });

  it('the ridge keeps its last shape while loading without a series', async () => {
    const { one, rerender } = draw(HERO);
    const before = one('path.front')?.getAttribute('d');
    await rerender({ loading: true, series: null, marker: null, flip: 'right' });
    expect(one('path.front')).toHaveAttribute('d', before);
    expect(one('.moon-label')).not.toBeNull();
    expect(one('header')).toHaveAttribute('data-flip', 'left');
    await rerender({ loading: false, series: [9, 1, 1, 2], flip: 'right' });
    expect(one('path.front')).not.toHaveAttribute('d', before);
    expect(one('header')).toHaveAttribute('data-flip', 'right');
  });

  describe('the line behind the text', () => {
    const TEXT: Partial<Props> = {
      ...HERO, sentence: [{ text: 'Mostly Saturdays.' }], meta: [[{ text: '95 artists' }]],
      children: createRawSnippet(() => ({ render: () => '<p class="note">12 listens</p>' }))
    };
    const boxes: Record<string, [number, number, number, number]> = {
      ridge: [200, 10, 1224, 452], statement: [244, 60, 400, 128], sentence: [244, 190, 500, 27],
      meta: [244, 225, 300, 20], note: [244, 260, 250, 18]
    };
    const place = () =>
      vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
        const name = Object.keys(boxes).find((c) => this.classList.contains(c));
        return new DOMRect(...(name ? boxes[name] : [0, 0, 0, 0] as const));
      });
    const covered = (mask: Element) => [...mask.querySelectorAll('g rect')].map((r) =>
      ['x', 'y', 'width', 'height'].map((name) => Number(r.getAttribute(name))));

    it('is dimmed where the text stands, and only the line', async () => {
      place();
      const { one, all } = draw(TEXT);
      await tick();
      const mask = one('mask')!;
      expect(one('path.front')).toHaveAttribute('mask', `url(#${mask.id})`);
      expect(all('[mask]')).toHaveLength(1);
      const rows = covered(mask);
      expect(rows).toHaveLength(4);
      ['statement', 'sentence', 'meta', 'note'].forEach((name, i) => {
        const [left, y, width, height] = boxes[name];
        const [rx, ry, rw, rh] = rows[i];
        expect(rx).toBeLessThan(left - 200);
        expect(ry).toBeLessThan(y - 10);
        expect(rx + rw).toBeGreaterThan(left - 200 + width);
        expect(ry + rh).toBeGreaterThan(y - 10 + height);
      });
    });

    it('is measured again when a note comes or goes on its own', async () => {
      place();
      const { one } = draw(TEXT);
      await waitFor(() => expect(covered(one('mask')!)).toHaveLength(4));
      const [more, note] = [one('.more')!, one('.note')!];
      note.remove();
      await waitFor(() => expect(covered(one('mask')!)).toHaveLength(3));
      more.append(note);
      await waitFor(() => expect(covered(one('mask')!)).toHaveLength(4));
    });

    it('has a mask of its own in each head', async () => {
      place();
      const ids = [draw(TEXT), draw(TEXT)].map(({ one }) => one('mask')?.id);
      expect(ids[0]).toBeTruthy();
      expect(ids[0]).not.toBe(ids[1]);
    });

    it('is whole on a phone, where the text stands above the ridge', async () => {
      onPhone();
      place();
      const { one } = draw(TEXT);
      await tick();
      expect(one('mask')).toBeNull();
      expect(one('path.front')).not.toHaveAttribute('mask');
    });
  });

  it('accent overrides the accent colour, also for text', () => {
    const { head } = draw({ accent: '#f38ba8' });
    expect(head.getAttribute('style')).toContain('--accent: #f38ba8');
    expect(head.style.getPropertyValue('--accent-text')).toBe('#f38ba8');
  });

  it('darkens an overridden accent for text in Latte', () => {
    theme.set('latte');
    const { head } = draw({ accent: '#f38ba8' });
    expect(head.style.getPropertyValue('--accent')).toBe('#f38ba8');
    expect(head.style.getPropertyValue('--accent-text'))
      .toBe(`oklch(from #f38ba8 min(l, ${LATTE_TEXT_LIGHTNESS}) c h)`);
  });

  it('lights the moon in the cover color when there is one', () => {
    const glow = (props: Partial<Props>) => {
      const { head, unmount } = draw({ ...HERO, ...props });
      const found = head.style.getPropertyValue('--glow');
      unmount();
      return found;
    };
    expect(glow({ accent: '#f38ba8' })).toBe('#f38ba8');
    expect(glow({})).toBe('');
  });

  it('hover shows the nearest bucket and ends when the pointer leaves', async () => {
    const tip = (i: number) => ({ label: `Dec ${i + 1}`, value: `${TEN[i]} songs` });
    const { head, one } = draw({ ...HERO, tip });
    await movePointer(head, 700, 300);
    expect(one('.tip')).toHaveTextContent('Dec 6 5 songs');
    for (const mark of ['.hair', '.dot']) expect(one(mark)).not.toBeNull();
    await fireEvent.pointerLeave(head);
    for (const mark of ['.tip', '.hair', '.dot']) expect(one(mark)).toBeNull();
  });

  it('lists the value of every bucket for those who cannot point at it', async () => {
    const tip = (i: number) => ({ label: `Dec ${i + 1}`, value: `${i} songs` });
    const { rerender } = draw({ ...HERO, tip });
    const rows = () => screen.queryAllByRole('listitem').map((li) => li.textContent);
    expect(rows()).toHaveLength(10);
    expect(rows().slice(0, 2)).toEqual(['Dec 1: 0 songs', 'Dec 2: 1 songs']);
    await rerender({ loading: true, series: null });
    expect(rows()).toEqual([]);
    await rerender({ loading: false, series: [4, 9] });
    expect(rows()).toEqual([]);
    await rerender({ series: TEN, tip: undefined });
    expect(rows()).toEqual([]);
  });

  it('the tooltip stays inside at both ends', async () => {
    vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(200);
    const { head, one } = draw({ ...HERO, tip: () => ({ label: 'Dec 1', value: '2 songs' }) });
    const centre = () => parseFloat((one('.tip') as HTMLElement).style.left);
    await movePointer(head, 0, 300);
    expect(centre() - 100).toBe(8);
    await movePointer(head, 1224, 300);
    expect(centre() + 100).toBe(1224 - 8);
  });

  it('shows no tooltip above the ridge or while loading', async () => {
    const tip = () => ({ label: 'Dec 1', value: '2 songs' });
    const { head, one, rerender } = draw({ ...HERO, tip });
    await movePointer(head, 700, 60);
    expect(one('.tip')).toBeNull();
    await movePointer(head, 700, 300);
    expect(one('.tip')).not.toBeNull();
    await rerender({ loading: true });
    expect(one('.tip')).toBeNull();
  });

  describe('the label of the nearer ridge behind', () => {
    const low = [0, 0, 0, 1, 9, 5, 4, 3, 0, 0];
    const behindLabel = 'previous 30 days';

    it('lies at the end under the headline', async () => {
      const { rerender } = draw({ ...HERO, series: low, behind: [low], behindLabel });
      expect(screen.getByText(behindLabel)).toHaveAttribute('x', '14');
      await rerender({ flip: 'right' });
      expect(screen.getByText(behindLabel)).toHaveAttribute('x', '1210');
    });

    it('is left out without a ridge behind', () => {
      draw({ ...HERO, series: low, behindLabel });
      expect(screen.queryByText(behindLabel)).toBeNull();
    });

    it('is left out where the ridge would run into the headline or is covered', async () => {
      const { rerender } = draw({ ...HERO, series: low, behind: [[9, 9, 9, 1]], behindLabel });
      expect(screen.queryByText(behindLabel)).toBeNull();
      await rerender({ series: [9, 9, 9, 1], behind: [low] });
      expect(screen.queryByText(behindLabel)).toBeNull();
    });
  });

  describe('on a phone', () => {
    it('stacks a ridge of 180 px with one period behind and a small moon', () => {
      onPhone();
      const { all, head, one } = draw({ ...HERO, behind: [TEN, TEN], behindLabel: 'previous 30 days' });
      expect(head.style.height).toBe('');
      expect(one('svg')).toHaveAttribute('height', '180');
      expect(all('path.behind')).toHaveLength(1);
      expect(all('circle').map((c) => c.getAttribute('r'))).toEqual(['30', '12']);
      expect(all('circle')[1]).toHaveAttribute('cy', '24');
      expect(screen.queryByText('previous 30 days')).toBeNull();
    });

    it('gives the moon label no more room than its side has', () => {
      onPhone();
      vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(308);
      const { one } = draw({ ...HERO, marker: { ...PEAK, index: 5 } });
      const { right, maxWidth } = (one('.moon-label') as HTMLElement).style;
      expect(308 - parseFloat(right) - parseFloat(maxWidth)).toBeGreaterThanOrEqual(0);
      expect(parseFloat(maxWidth)).toBeGreaterThan(110);
    });
  });
});

describe('the colours of parts that rise or fall', () => {
  const tokens = readFileSync('src/lib/theme/tokens.css', 'utf8');
  const source = readFileSync('src/lib/components/PageHead.svelte', 'utf8');
  const latteAt = tokens.indexOf(":root[data-theme='latte'] {");
  const blocks = { mocha: tokens.slice(0, latteAt), latte: tokens.slice(latteAt) };

  function hex(block: string, name: string): string {
    const value = block.match(new RegExp(`\\s${name}: ([^;]+);`))![1];
    return value.startsWith('var(') ? hex(block, value.slice(4, -1)) : value;
  }
  it.each(['mocha', 'latte'] as const)('are readable on the head in %s', (name) => {
    for (const tone of ['up', 'down']) {
      const token = source.match(new RegExp(`\\.page-head \\.${tone} \\{\\s*color: var\\((--[\\w-]+)\\)`))![1];
      for (const ground of ['--hero-top', '--hero-bottom']) {
        const ratio = contrast(hex(blocks[name], token), hex(blocks[name], ground));
        expect(ratio, `${tone} on ${ground}`).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it('does not paint a falling number as an error', () => {
    expect(source).toMatch(/\.page-head \.down \{\s*color: var\(--accent-text\)/);
  });

  it('stay the same in Mocha', () => {
    expect(hex(blocks.mocha, '--success-text')).toBe(hex(blocks.mocha, '--success'));
    expect(hex(blocks.mocha, '--error-text')).toBe(hex(blocks.mocha, '--error'));
  });
});
