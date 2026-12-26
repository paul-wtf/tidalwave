import { createEvent, fireEvent, render, screen } from '@testing-library/svelte';
import { createRawSnippet, flushSync, type ComponentProps } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addDays, type Span } from '#lib/days.ts';
import TimeStrip from './TimeStrip.svelte';

const HISTORY = {
  state: 'ready', span: { from: '2021-05-27', to: '2026-12-25' }, counts: new Array(2039).fill(1)
} as const satisfies ComponentProps<typeof TimeStrip>['history'];
const MONTH = { from: '2026-11-26', to: '2026-12-25' };
const WIDTH = 720;   // 2 px per day in the 360 days around a month

const popover = createRawSnippet<[() => void]>((close) => ({
  render: () => '<button>Pick</button>',
  setup: (node) => {
    node.addEventListener('click', () => close()());
  }
}));

function setup(props: Partial<ComponentProps<typeof TimeStrip>> = {}) {
  const oncommit = vi.fn<(span: Span) => void>();
  const onpreset = vi.fn();
  const view = render(TimeStrip, {
    history: HISTORY, span: MONTH, today: '2026-12-25',
    presets: ['7d', '30d', '90d', '365d', 'all'], active: '30d',
    lines: ['Nov 26 – Dec 25', 'Last 30 days'], oncommit, onpreset, popover, ...props
  });
  oncommit.mockImplementation((span) => void view.rerender({ span }));
  return { ...view, oncommit, onpreset };
}

const slider = () => screen.getByRole('slider', { name: 'Selected range' });
const readout = () => document.querySelector<HTMLButtonElement>('button[aria-haspopup="dialog"]')!;
const press = (key: string, init = {}) => fireEvent.keyDown(slider(), { key, ...init });

function pointer(type: 'pointerdown' | 'pointermove' | 'pointerup' | 'pointercancel', target: Element, x: number, init: MouseEventInit & { pointerId?: number } = {}) {
  const { pointerId = 1, ...mouse } = init;
  const event = new MouseEvent(type, { bubbles: true, cancelable: true, clientX: x, button: 0, ...mouse });
  return fireEvent(target, Object.assign(event, { pointerId }));
}

beforeEach(() => {
  vi.useFakeTimers();
  Element.prototype.setPointerCapture = vi.fn();
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('TimeStrip keyboard', () => {
  it('ArrowLeft moves one day and commits 250 ms after the last key', async () => {
    const { oncommit } = setup();
    slider().focus();
    await press('ArrowLeft');
    vi.advanceTimersByTime(100);
    await press('ArrowLeft');
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 24 to Dec 23, 30 days');
    vi.advanceTimersByTime(249);
    expect(oncommit).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2026-11-24', to: '2026-12-23' });
  });

  it('Shift+ArrowLeft moves by the selection length', async () => {
    const { oncommit } = setup();
    await press('ArrowLeft', { shiftKey: true });
    vi.advanceTimersByTime(250);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2026-10-27', to: '2026-11-25' });
  });

  it('Home and End go to the ends of the history', async () => {
    const { oncommit } = setup();
    await press('Home');
    vi.advanceTimersByTime(250);
    expect(oncommit).toHaveBeenLastCalledWith({ from: '2021-05-27', to: '2021-06-25' });
    flushSync();
    await press('End');
    vi.advanceTimersByTime(250);
    expect(oncommit).toHaveBeenLastCalledWith(MONTH);
    expect(oncommit).toHaveBeenCalledTimes(2);
  });

  it('ArrowRight at the end of the history does not commit', async () => {
    const { oncommit } = setup();
    await press('ArrowRight');
    expect(readout()).toHaveTextContent('Last 30 days');
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });

  it('does not commit when moved there and back', async () => {
    const { oncommit } = setup();
    await press('ArrowLeft');
    await press('ArrowRight');
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });

  it('leaves browser shortcuts alone', async () => {
    setup();
    const event = createEvent.keyDown(slider(), { key: 'ArrowLeft', altKey: true });
    await fireEvent(slider(), event);
    expect(event.defaultPrevented).toBe(false);
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 26 to Dec 25, 30 days');
  });

  it('a history of three days shows one window over all of it', async () => {
    const span = { from: '2026-12-23', to: '2026-12-25' };
    const { oncommit } = setup({ history: { state: 'ready', span, counts: [1, 2, 3] }, span });
    expect(slider()).toHaveAttribute('aria-valuemax', '2');
    expect(slider()).toHaveAttribute('aria-valuenow', '0');
    await press('ArrowLeft');
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });
});

describe('TimeStrip draft', () => {
  it('shows the moved window in the readout until it is committed', async () => {
    setup();
    expect(readout()).toHaveTextContent('Last 30 days');
    await press('ArrowLeft');
    expect(readout()).toHaveTextContent('Nov 25 – Dec 24');
    expect(readout()).toHaveTextContent('30 days selected');
  });

  it('leaves no preset pressed until it is back at the span', async () => {
    setup();
    await press('ArrowLeft');
    expect(screen.queryByRole('button', { pressed: true })).toBeNull();
    await press('ArrowRight');
    expect(screen.getByRole('button', { pressed: true })).toHaveTextContent('30d');
  });

  it('is dropped by a preset click', async () => {
    const { oncommit, onpreset } = setup();
    await press('ArrowLeft');
    await fireEvent.click(screen.getByRole('button', { name: '30d' }));
    expect(onpreset).toHaveBeenCalledExactlyOnceWith('30d');
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 26 to Dec 25, 30 days');
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });

  it('is dropped when the span changes from outside, but not by an equal one', async () => {
    const { oncommit, rerender } = setup();
    await press('ArrowLeft');
    await rerender({ span: { ...MONTH } });
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 25 to Dec 24, 30 days');
    await rerender({ span: { from: '2026-12-19', to: '2026-12-25' } });
    expect(slider()).toHaveAttribute('aria-valuetext', 'Dec 19 to Dec 25, 7 days');
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });

  it('is not committed after the strip is gone', async () => {
    const { oncommit, unmount } = setup();
    await press('ArrowLeft');
    unmount();
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });
});

describe('TimeStrip pointer', () => {
  beforeEach(() => {
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(WIDTH);
  });

  const strip = () => slider().parentElement!;
  const historyRow = () => document.querySelector('.history')!;
  const visibleDays = () => strip().querySelector('svg')!.getAttribute('viewBox');

  it.each([['strip', 690], ['history row', 700]])('ignores a slip of 1 px in the %s', async (row, x) => {
    const span = { from: '2026-09-27', to: '2026-12-25' };
    setup({ span, active: '90d' });
    const target = row === 'strip' ? slider() : historyRow();
    await pointer('pointerdown', target, x);
    const pressed = slider().getAttribute('aria-valuetext');
    await pointer('pointermove', target, x - 1);
    expect(slider()).toHaveAttribute('aria-valuetext', pressed);
    await pointer('pointermove', target, x - 4);
    expect(slider()).not.toHaveAttribute('aria-valuetext', pressed);
  });

  it('commits nothing after a slip of 1 px on the window', async () => {
    const { oncommit } = setup({ span: { from: '2026-09-27', to: '2026-12-25' }, active: '90d' });
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 689);
    await pointer('pointerup', strip(), 689);
    expect(oncommit).not.toHaveBeenCalled();
  });

  it('follows only the pointer that started the drag', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointerdown', strip(), 100, { pointerId: 2 });
    await pointer('pointermove', strip(), 200, { pointerId: 2 });
    await pointer('pointerup', strip(), 200, { pointerId: 2 });
    await pointer('pointercancel', strip(), 200, { pointerId: 2 });
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 26 to Dec 25, 30 days');
    expect(oncommit).not.toHaveBeenCalled();
    await pointer('pointermove', strip(), 670);
    await pointer('pointerup', strip(), 670);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2026-11-16', to: '2026-12-15' });
  });

  it.each([['strip', 5], ['history', 300]])('shows the same days again after a cancelled press in the %s', async (row, x) => {
    setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 400);
    await pointer('pointerup', strip(), 400);
    const before = visibleDays();
    const target = row === 'strip' ? strip() : historyRow();
    await pointer('pointerdown', target, x);
    expect(visibleDays()).not.toBe(before);
    await pointer('pointercancel', target, x);
    expect(visibleDays()).toBe(before);
  });

  it.each(['cancel', 'fold'])('shows the same days again when a pan ends with a %s', async (end) => {
    const { rerender } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 400);
    await pointer('pointerup', strip(), 400);
    const before = visibleDays();
    await pointer('pointerdown', slider(), 400);
    await pointer('pointermove', strip(), 10);
    vi.advanceTimersByTime(400);
    flushSync();
    expect(visibleDays()).not.toBe(before);
    if (end === 'cancel') await pointer('pointercancel', strip(), 10);
    await rerender({ folded: end === 'fold' });
    await rerender({ folded: false });
    expect(visibleDays()).toBe(before);
  });

  it('drags the window by days and commits on release', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 670);
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 16 to Dec 15, 30 days');
    vi.advanceTimersByTime(1000);
    expect(oncommit).not.toHaveBeenCalled();
    await pointer('pointerup', strip(), 670);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2026-11-16', to: '2026-12-15' });
  });

  it('does not commit a window dragged there and back', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 670);
    await pointer('pointermove', strip(), 690);
    await pointer('pointerup', strip(), 690);
    expect(oncommit).not.toHaveBeenCalled();
    expect(readout()).toHaveTextContent('Last 30 days');
  });

  it('drops the drag on pointercancel', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 600);
    await pointer('pointercancel', strip(), 600);
    expect(slider()).toHaveAttribute('aria-valuetext', 'Nov 26 to Dec 25, 30 days');
    await pointer('pointermove', strip(), 500);
    await pointer('pointerup', strip(), 500);
    expect(oncommit).not.toHaveBeenCalled();
  });

  it('drops the drag when the strip folds', async () => {
    const { oncommit, rerender } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 10);
    await rerender({ folded: true });
    expect(readout()).toHaveTextContent('Last 30 days');
    await rerender({ folded: false });
    await press('ArrowLeft');
    vi.advanceTimersByTime(250);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2026-11-25', to: '2026-12-24' });
  });

  it('centres the selection on a clicked day', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', strip(), 360);
    await pointer('pointerup', strip(), 360);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2026-06-15', to: '2026-07-14' });
  });

  it('pans one day every 40 ms while the pointer is held near an end', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', slider(), 690);
    await pointer('pointermove', strip(), 10);
    expect(slider()).toHaveAttribute('aria-valuetext', 'Dec 31, 2025 to Jan 29, 2026, 30 days');
    vi.advanceTimersByTime(400);
    flushSync();
    expect(slider()).toHaveAttribute('aria-valuetext', 'Dec 21, 2025 to Jan 19, 2026, 30 days');
    await pointer('pointerup', strip(), 10);
    vi.advanceTimersByTime(400);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2025-12-21', to: '2026-01-19' });
  });

  it.each([5, 4])('does not pan on a press at 5 px that is released at %i px', async (x) => {
    const { oncommit } = setup();
    await pointer('pointerdown', strip(), 5);
    await pointer('pointermove', strip(), x);
    vi.advanceTimersByTime(400);
    await pointer('pointerup', strip(), x);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2025-12-19', to: '2026-01-17' });
  });

  it('jumps in the history row and follows the pointer there', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', historyRow(), 300);
    await pointer('pointermove', historyRow(), 0);
    expect(oncommit).not.toHaveBeenCalled();
    await pointer('pointerup', historyRow(), 0);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2021-05-27', to: '2021-06-25' });
  });

  it('ignores the other mouse buttons', async () => {
    const { oncommit } = setup();
    await pointer('pointerdown', strip(), 360, { button: 2 });
    await pointer('pointerup', strip(), 360, { button: 2 });
    expect(oncommit).not.toHaveBeenCalled();
  });
});

describe('TimeStrip with a selection outside the history', () => {
  const BEFORE = { from: '2019-01-01', to: '2019-01-31' };
  const AFTER = { from: '2027-03-01', to: '2027-03-31' };
  const outside = (span: Span) => setup({ span, active: null, lines: ['stored dates', '31 days selected'] });

  beforeEach(() => {
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(WIDTH);
  });

  it.each([
    [BEFORE, 'Jan 1, 2019 to Jan 31, 2019, 31 days', '0'],
    [AFTER, 'Mar 1, 2027 to Mar 31, 2027, 31 days', '2038']
  ])('draws no window for %o and names all its days', (span, text, now) => {
    outside(span);
    expect(slider()).toHaveClass('outside');
    expect(slider()).toHaveAttribute('aria-valuetext', text);
    expect(slider()).toHaveAttribute('aria-valuenow', now);
    expect(readout()).toHaveTextContent('stored dates');
  });

  it.each([
    [BEFORE, 'ArrowRight', { from: '2021-05-27', to: '2021-06-26' }],
    [BEFORE, 'ArrowLeft', { from: '2021-05-27', to: '2021-06-26' }],
    [AFTER, 'ArrowLeft', { from: '2026-11-25', to: '2026-12-25' }]
  ])('a key moves %o in full length to the near end: %s', async (span, key, expected) => {
    const { oncommit } = outside(span);
    slider().focus();
    await press(key);
    expect(slider()).not.toHaveClass('outside');
    expect(slider()).toHaveFocus();
    vi.advanceTimersByTime(250);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith(expected);
  });

  it.each([
    ['.strip', { from: '2021-11-14', to: '2021-12-14' }],
    ['.history', { from: '2024-02-25', to: '2024-03-26' }]
  ])('a click in %s centres the full length there', async (row, expected) => {
    const { oncommit } = outside(BEFORE);
    const target = document.querySelector(row)!;
    await pointer('pointerdown', target, 360);
    expect(slider()).not.toHaveClass('outside');
    await pointer('pointerup', target, 360);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith(expected);
  });

  it('pans while the pointer is held near an end', async () => {
    const { oncommit } = outside(BEFORE);
    const strip = document.querySelector('.strip')!;
    await pointer('pointerdown', strip, 360);
    await pointer('pointermove', strip, 710);
    vi.advanceTimersByTime(400);
    await pointer('pointerup', strip, 710);
    expect(oncommit).toHaveBeenCalledExactlyOnceWith({ from: '2022-05-13', to: '2022-06-12' });
  });

  it('draws the shared days of a selection partly outside and names all of it', async () => {
    const { oncommit } = setup({ span: { from: '2021-05-01', to: '2021-06-30' }, active: null });
    expect(slider()).not.toHaveClass('outside');
    expect(slider()).toHaveStyle({ left: '0px', width: '60px' });
    expect(slider()).toHaveAttribute('aria-valuenow', '0');
    expect(slider()).toHaveAttribute('aria-valuetext', 'May 1, 2021 to Jun 30, 2021, 61 days');

    await press('ArrowRight');
    expect(slider()).toHaveAttribute('aria-valuetext', 'May 28, 2021 to Jul 1, 2021, 35 days');
    await press('ArrowLeft');
    expect(slider()).toHaveAttribute('aria-valuetext', 'May 1, 2021 to Jun 30, 2021, 61 days');
    vi.advanceTimersByTime(250);
    expect(oncommit).not.toHaveBeenCalled();
  });
});

describe('TimeStrip states', () => {
  it('presets report their key and show the pressed one', async () => {
    const { onpreset } = setup();
    expect(screen.getByRole('region', { name: 'Time range' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '30d' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: '90d' })).toHaveAttribute('aria-pressed', 'false');
    await fireEvent.click(screen.getByRole('button', { name: '90d' }));
    expect(onpreset).toHaveBeenCalledExactlyOnceWith('90d');
  });

  it('names the year once when the history starts on January 1 and fills the strip', () => {
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(WIDTH);
    const span = { from: '2026-01-01', to: '2026-12-25' };
    setup({ history: { state: 'ready', span, counts: new Array(359).fill(1) } });
    const labels = [...document.querySelectorAll('.history span, .labels span')].map((l) => l.textContent);
    expect(labels.filter((text) => text === '2026')).toHaveLength(1);
  });

  it('draws the history once when the strip shows all of it', async () => {
    const curves = () => document.querySelectorAll('.track path');
    const { rerender } = setup();
    expect(curves()).toHaveLength(2);
    await rerender({ span: HISTORY.span });
    expect(curves()).toHaveLength(1);
    expect(document.querySelector('.history')).toBeNull();
    await rerender({ span: MONTH });
    expect(curves()).toHaveLength(2);
  });

  it('draws a history with more days than a call takes arguments', () => {
    const counts = new Array(200_000).fill(1);
    setup({ history: { state: 'ready', span: { from: addDays('2026-12-25', 1 - counts.length), to: '2026-12-25' }, counts } });
    expect(slider()).toHaveAttribute('aria-valuemax', '199999');
  });

  it('an empty history disables the presets', () => {
    setup({ history: { state: 'empty' }, span: null });
    for (const name of ['7d', '30d', '90d', '1y', 'all']) {
      expect(screen.getByRole('button', { name })).toBeDisabled();
    }
    expect(screen.getByText('No listens yet')).toBeInTheDocument();
    expect(screen.queryByRole('slider')).toBeNull();
  });

  it.each(['loading', 'unavailable'] as const)('a history that is %s keeps presets and readout usable', async (state) => {
    setup({ history: { state }, span: null });
    expect(screen.queryByRole('slider')).toBeNull();
    expect(screen.getByRole('button', { name: '7d' })).toBeEnabled();
    await fireEvent.click(readout());
    expect(screen.getByRole('dialog', { name: 'Range' })).toBeInTheDocument();
  });

  it('folded shows presets and dates, and a tap unfolds it', async () => {
    const onunfold = vi.fn();
    setup({ folded: true, onunfold });
    expect(screen.queryByRole('slider')).toBeNull();
    expect(screen.getByRole('button', { name: '30d' })).toBeInTheDocument();
    expect(readout()).toHaveTextContent('Nov 26 – Dec 25');
    await fireEvent.click(screen.getByRole('region', { name: 'Time range' }));
    expect(onunfold).toHaveBeenCalledOnce();
  });
});

describe('TimeStrip popover', () => {
  it('the readout opens the popover and Escape closes it', async () => {
    setup();
    expect(readout()).toHaveAttribute('aria-expanded', 'false');
    await fireEvent.click(readout());
    expect(readout()).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('dialog', { name: 'Range' })).toHaveFocus();
    await fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(readout()).toHaveFocus();
  });

  it('closes from its content and by a click outside, not by one inside', async () => {
    setup();
    await fireEvent.click(readout());
    await fireEvent.click(screen.getByRole('dialog'));
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    await fireEvent.click(screen.getByRole('button', { name: 'Pick' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(readout()).toHaveFocus();
    await fireEvent.click(readout());
    await fireEvent.click(document.body);
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
