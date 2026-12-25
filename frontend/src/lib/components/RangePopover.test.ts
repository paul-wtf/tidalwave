import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';
import RangePopover from './RangePopover.svelte';
import { range } from '#lib/stores/range.ts';
import { sharedRange } from '#lib/stores/sharedRange.ts';

const NOVEMBER = { from: '2026-11-01', to: '2026-11-30' };
const button = (name: string) => screen.getByRole('button', { name });

async function enter(from: string, to: string) {
  const user = userEvent.setup();
  await user.clear(screen.getByLabelText('From'));
  await user.type(screen.getByLabelText('From'), from);
  await user.clear(screen.getByLabelText('To'));
  await user.type(screen.getByLabelText('To'), to);
}

beforeEach(() => {
  range.set({ kind: 'rolling', key: '30d' });
  sharedRange.set(null);
});

describe('RangePopover', () => {
  it('Last 24 hours sets the rolling range and closes', async () => {
    const onclose = vi.fn();
    render(RangePopover, { mode: 'own', onclose });
    await userEvent.click(button('Last 24 hours'));
    expect(get(range)).toEqual({ kind: 'rolling', key: '24h' });
    expect(onclose).toHaveBeenCalledOnce();
  });

  it('selects a calendar range, closes, and shows it as pressed', async () => {
    const onclose = vi.fn();
    render(RangePopover, { mode: 'own', onclose });
    expect(button('Last month')).toHaveAttribute('aria-pressed', 'false');
    await userEvent.click(button('Last month'));
    expect(get(range)).toEqual({ kind: 'calendar', key: 'last_month' });
    expect(button('Last month')).toHaveAttribute('aria-pressed', 'true');
    expect(onclose).toHaveBeenCalledOnce();
  });

  it('applies custom dates and closes', async () => {
    const onclose = vi.fn();
    render(RangePopover, { mode: 'own', onclose });
    expect(button('Apply')).toBeDisabled();
    await enter('2026-10-01', '2026-10-31');
    expect(get(range)).toEqual({ kind: 'rolling', key: '30d' });
    await userEvent.click(button('Apply'));
    expect(get(range)).toEqual({ kind: 'custom', from: '2026-10-01', to: '2026-10-31' });
    expect(onclose).toHaveBeenCalledOnce();
  });

  it('does not apply dates in the wrong order', async () => {
    render(RangePopover, { mode: 'own', onclose: vi.fn() });
    await enter('2026-10-31', '2026-10-01');
    expect(button('Apply')).toBeDisabled();
  });

  it('opens an active custom range with its dates filled in', () => {
    range.set({ kind: 'custom', from: '2025-12-20', to: '2026-01-05' });
    render(RangePopover, { mode: 'own', onclose: vi.fn() });
    expect(screen.getByLabelText('From')).toHaveValue('2025-12-20');
    expect(screen.getByLabelText('To')).toHaveValue('2026-01-05');
  });

  it('shared mode offers only dates and clamps them to the bounds', async () => {
    const onclose = vi.fn();
    render(RangePopover, { mode: 'shared', bounds: NOVEMBER, onclose });
    expect(screen.queryByRole('button', { name: 'Last 24 hours' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'This week' })).toBeNull();
    await enter('2026-10-20', '2026-11-10');
    await userEvent.click(button('Apply'));
    expect(get(sharedRange)).toEqual({ from: '2026-11-01', to: '2026-11-10' });
    expect(get(range)).toEqual({ kind: 'rolling', key: '30d' });
    await userEvent.click(button('Reset'));
    expect(get(sharedRange)).toBeNull();
    expect(onclose).toHaveBeenCalledTimes(2);
  });

  it('shared mode starts with the dates in use and refuses dates outside the bounds', async () => {
    render(RangePopover, { mode: 'shared', bounds: NOVEMBER, onclose: vi.fn() });
    expect(screen.getByLabelText('From')).toHaveValue('2026-11-01');
    expect(screen.getByLabelText('To')).toHaveValue('2026-11-30');
    expect(screen.queryByRole('button', { name: 'Reset' })).toBeNull();
    await enter('2026-09-01', '2026-09-30');
    expect(button('Apply')).toBeDisabled();
  });
});
