import { fireEvent, render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, it, expect, vi } from 'vitest';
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
    expect(screen.getByText('rock: 100 listens')).toBeInTheDocument();
    await userEvent.click(button('rock'));
    expect(pressed()).toEqual([]);
    expect(screen.queryByText('rock: 100 listens')).toBeNull();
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
    expect(screen.queryByText('jazz: 50 listens')).toBeNull();
    await fireEvent.pointerEnter(area, { pointerType: 'mouse' });
    expect(screen.getByText('jazz: 50 listens')).toBeInTheDocument();
    expect(pressed()).toEqual([]);
    await fireEvent.pointerLeave(area, { pointerType: 'mouse' });
    expect(screen.queryByText('jazz: 50 listens')).toBeNull();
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
    expect(screen.getByText('rock: 1,200 listens')).toBeInTheDocument();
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
    afterEach(() => vi.restoreAllMocks());

    it('writes names on the areas that have room for them', () => {
      vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(680);
      const { container } = render(TasteEvolution, { evolution });
      const written = [...container.querySelectorAll('[aria-hidden="true"] span')].map((el) => el.textContent);
      expect(written).toEqual(['rock', 'jazz']);
    });
  });
});
