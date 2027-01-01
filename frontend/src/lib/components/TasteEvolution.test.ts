import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, it, expect, vi } from 'vitest';
import TasteEvolution from './TasteEvolution.svelte';

const periods = ['2026-09-01', '2026-10-01'];
const rock = { name: 'rock', values: [40, 60] };
const jazz = { name: 'jazz', values: [30, 20] };
const folk = { name: 'folk', values: [1, 1] };
const genres = (...series: { name: string; values: number[] }[]) => ({
  bucket: 'month' as const,
  genres: { periods, series },
  decades: { periods, series: [{ name: '2010s', values: [10, 20] }] }
});
const evolution = genres(rock, jazz, folk);

const group = (name: string) => within(screen.getByRole('group', { name }));
const names = (buttons: HTMLElement[]) => buttons.map((b) => b.textContent?.trim());
const series = () => names(group('Series').getAllByRole('button'));
const pressed = () => names(group('Series').queryAllByRole('button', { pressed: true }));
const button = (name: string) => screen.getByRole('button', { name });
const line = () => document.querySelector('.count')?.textContent?.trim();
const announced = () => screen.getByRole('status').textContent?.trim();

describe('TasteEvolution', () => {
  it('is a block without a card', () => {
    const { container } = render(TasteEvolution, { evolution });
    expect(container.querySelector('section')).not.toHaveClass('glass');
    expect(screen.getByRole('heading', { level: 3, name: 'Taste over time' })).toBeInTheDocument();
  });

  it('names the active button of both switches', async () => {
    render(TasteEvolution, { evolution, onBucketChange: () => {} });
    const switches = (pressed: boolean) =>
      ['Dimension', 'Granularity'].flatMap((name) => names(group(name).getAllByRole('button', { pressed })));
    expect(switches(true)).toEqual(['Genres', 'Monthly']);
    expect(switches(false)).toEqual(['Decades', 'Yearly']);
    await userEvent.click(button('Decades'));
    expect(switches(true)).toEqual(['Decades', 'Monthly']);
  });

  it('names every series as a button', () => {
    render(TasteEvolution, { evolution });
    expect(series()).toEqual(['rock', 'jazz', 'folk']);
    expect(pressed()).toEqual([]);
  });

  it('selects a series by button and clears it again', async () => {
    render(TasteEvolution, { evolution });
    await userEvent.click(button('rock'));
    expect(pressed()).toEqual(['rock']);
    expect(line()).toBe('rock: 100 listens');
    await userEvent.click(button('rock'));
    expect(pressed()).toEqual([]);
    expect(line()).toBe('');
  });

  it('counts a single listen in the singular', async () => {
    render(TasteEvolution, { evolution: genres({ name: 'folk', values: [0, 1] }) });
    await userEvent.click(button('folk'));
    expect(line()).toBe('folk: 1 listen');
  });

  it('selects a series by its area', async () => {
    const { container } = render(TasteEvolution, { evolution });
    await userEvent.click(container.querySelectorAll('polygon')[1]);
    expect(pressed()).toEqual(['jazz']);
  });

  it('has one selected series at a time', async () => {
    render(TasteEvolution, { evolution });
    await userEvent.click(button('rock'));
    await userEvent.click(button('jazz'));
    expect(pressed()).toEqual(['jazz']);
  });

  it('shows the area under a mouse without selecting it', async () => {
    const { container } = render(TasteEvolution, { evolution });
    const area = container.querySelectorAll('polygon')[1];
    await fireEvent.pointerEnter(area, { pointerType: 'touch' });
    expect(line()).toBe('');
    await fireEvent.pointerEnter(area, { pointerType: 'mouse' });
    expect(line()).toBe('jazz: 50 listens');
    expect(pressed()).toEqual([]);
    await fireEvent.pointerLeave(area, { pointerType: 'mouse' });
    expect(line()).toBe('');
  });

  it('lights the selected area again when the mouse leaves another one', async () => {
    const { container } = render(TasteEvolution, { evolution });
    const areas = [...container.querySelectorAll('polygon')];
    const lit = () => areas.map((area) => area.classList.contains('shown'));
    await userEvent.click(button('rock'));
    expect(lit()).toEqual([true, false, false]);
    await fireEvent.pointerEnter(areas[1], { pointerType: 'mouse' });
    expect(lit()).toEqual([false, true, false]);
    expect(pressed()).toEqual(['rock']);
    await fireEvent.pointerLeave(areas[1], { pointerType: 'mouse' });
    expect(lit()).toEqual([true, false, false]);
  });

  it('announces the selected series, but not the one under the mouse', async () => {
    const { container } = render(TasteEvolution, { evolution });
    const area = container.querySelectorAll('polygon')[1];
    await fireEvent.pointerEnter(area, { pointerType: 'mouse' });
    expect(announced()).toBe('');
    await userEvent.click(button('rock'));
    await fireEvent.pointerEnter(area, { pointerType: 'mouse' });
    expect(line()).toBe('jazz: 50 listens');
    expect(announced()).toBe('rock: 100 listens');
    await userEvent.click(button('rock'));
    expect(announced()).toBe('');
    expect(container.querySelectorAll('[aria-live]')).toHaveLength(0);
  });

  it('forgets the mouse when its area disappears', async () => {
    const { container, rerender } = render(TasteEvolution, { evolution });
    await fireEvent.pointerEnter(container.querySelectorAll('polygon')[1], { pointerType: 'mouse' });
    await rerender({ evolution: genres(rock) });
    await rerender({ evolution });
    expect(line()).toBe('');
  });

  it('forgets the selection when the dimension changes', async () => {
    render(TasteEvolution, { evolution });
    await userEvent.click(button('rock'));
    await userEvent.click(button('Decades'));
    expect(series()).toEqual(['2010s']);
    expect(pressed()).toEqual([]);
    expect(screen.queryByText(/rock/)).toBeNull();
    await userEvent.click(button('Genres'));
    expect(pressed()).toEqual([]);
  });

  it('keeps the selection across months and years', async () => {
    const { rerender } = render(TasteEvolution, { evolution });
    await userEvent.click(button('rock'));
    const years = { ...genres(jazz, { name: 'rock', values: [400, 800] }), bucket: 'year' as const };
    await rerender({ evolution: years });
    expect(pressed()).toEqual(['rock']);
    expect(line()).toBe('rock: 1,200 listens');
    await rerender({ evolution: genres(jazz) });
    expect(pressed()).toEqual([]);
    expect(screen.queryByText(/rock/)).toBeNull();
  });

  it('draws a series without listens', () => {
    const { container } = render(TasteEvolution, { evolution: genres({ name: 'rock', values: [0, 0] }) });
    expect(series()).toEqual(['rock']);
    expect(container.querySelectorAll('polygon')).toHaveLength(1);
    for (const shape of container.querySelectorAll('polygon, polyline')) {
      expect(shape.getAttribute('points')).not.toContain('NaN');
    }
  });

  describe('at 680 px', () => {
    const getContext = () => vi.spyOn(HTMLCanvasElement.prototype, 'getContext');
    const written = (container: HTMLElement) =>
      [...container.querySelectorAll('[aria-hidden="true"] span')].map((el) => el.textContent);
    beforeEach(() => {
      vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(680);
    });
    afterEach(() => {
      vi.restoreAllMocks();
      Reflect.deleteProperty(document, 'fonts');
    });

    it('writes names on the areas that have room for them', () => {
      getContext().mockReturnValue(null);
      const { container } = render(TasteEvolution, { evolution });
      expect(written(container)).toEqual(['rock', 'jazz']);
    });

    it('measures the names again once the fonts are there', async () => {
      let wide = 'rock';
      const measureText = (text: string) => ({ width: text === wide ? 700 : 30 });
      getContext().mockReturnValue({ measureText } as never);
      let arrive = () => {};
      const ready = new Promise<void>((resolve) => (arrive = resolve));
      Object.defineProperty(document, 'fonts', { configurable: true, value: { ready } });
      const { container } = render(TasteEvolution, { evolution });
      expect(written(container)).toEqual(['jazz']);
      wide = 'jazz';
      arrive();
      await waitFor(() => expect(written(container)).toEqual(['rock']));
    });
  });
});
