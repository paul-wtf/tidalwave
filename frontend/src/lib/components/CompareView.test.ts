import { readFileSync } from 'node:fs';
import { act, render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { describe, it, expect, beforeEach, vi } from 'vitest';

const goto = vi.fn();
vi.mock('$app/navigation', () => ({ goto: (...a: unknown[]) => goto(...a) }));

import CompareView from './CompareView.svelte';
import { dialPoint, dialSector } from '#lib/dial.ts';
import { auth } from '#lib/stores/auth.ts';
import { clearHistory, loadHistory } from '#lib/stores/history.ts';
import { range, rangeQuery } from '#lib/stores/range.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';
import { titleHeads } from '#lib/test/titleHeads.ts';
import type { Comparison } from '#lib/api/client.ts';

const data: Comparison = {
  id: 3, partner: 'bob', created_at: '2026-11-01T10:00:00Z',
  overlap: 0.4237, listens: { you: 1234, partner: 980 }, shared_artists: 12,
  shared: [{ artist: 'Kavinsky', you: 60, partner: 20 }, { artist: 'Daft Punk', you: 3, partner: 40 }],
  only_you: [{ artist: 'Timecop1983', count: 22 }],
  only_partner: [{ artist: 'Perturbator', count: 31 }]
};

describe('CompareView', () => {
  beforeEach(() => {
    auth.set({ user: { username: 'alice', timezone: 'UTC' } as never, loading: false });
    range.set({ kind: 'calendar', key: 'last_month' });
  });

  it('opens with a title head that names the range and the counts', async () => {
    stubFetch(() => Response.json(data));
    const { container } = render(CompareView, { id: 3 });
    const counts = await screen.findByText(/^You: 1,234 listens · bob: 980 listens/);
    expect(titleHeads(container)).toEqual([{ eyebrow: 'compare · last month', title: 'You and bob' }]);
    expect(counts.closest('header.page-head')).not.toBeNull();
  });

  it('names the range of the numbers it shows while another one loads', async () => {
    const { release } = stubDeferredFetch(
      (u) => (u.searchParams.has('start') ? data : { ...data, overlap: 0.9 }),
      (u) => !u.searchParams.has('start')
    );
    const { container } = render(CompareView, { id: 3 });
    await screen.findByText('42%');
    await act(() => range.set({ kind: 'rolling', key: 'all' }));
    expect(titleHeads(container)[0].eyebrow).toBe('compare · last month');
    release();
    await screen.findByText('90%');
    expect(titleHeads(container)[0].eyebrow).toBe('compare · all time');
  });

  it('asks for the pair with the selected range', async () => {
    const seen = stubFetch(() => Response.json(data));
    render(CompareView, { id: 3 });
    await screen.findByText('42%');
    expect(seen[0]).toMatch(/^GET \/comparisons\/3\?start=\d{4}-\d{2}-01&end=\d{4}-\d{2}-01/);
  });

  it('asks once when the history arrives and only changes the bucket', async () => {
    range.set({ kind: 'rolling', key: 'all' });
    clearHistory();
    const seen = stubFetch((_, url) =>
      Response.json(url.startsWith('/stats/history') ? [{ period: '2026-12-01T00:00:00', count: 1 }] : data)
    );
    render(CompareView, { id: 3 });
    await screen.findByText('42%');
    expect(get(rangeQuery).bucket).toBe('month');
    await act(() => loadHistory(undefined, { last: '2026-12-20' }));
    expect(get(rangeQuery).bucket).toBe('day');
    expect(seen.filter((call) => call.includes('/comparisons/'))).toEqual(['GET /comparisons/3']);
    clearHistory();
  });

  it('shows the overlap and names how it is measured', async () => {
    stubFetch(() => Response.json(data));
    render(CompareView, { id: 3 });
    expect(await screen.findByRole('heading', { name: 'You and bob' })).toBeInTheDocument();
    expect(screen.getByText('42%')).toBeInTheDocument();
    expect(screen.getByText(/smaller of your two shares/)).toBeInTheDocument();
    expect(screen.getByText(/12 artists in common/)).toBeInTheDocument();
  });

  it('lists shared artists with both counts and what only one side heard', async () => {
    stubFetch(() => Response.json(data));
    render(CompareView, { id: 3 });
    const shared = await screen.findByRole('region', { name: 'Shared artists' });
    const kavinsky = within(shared).getByRole('listitem', { name: 'Kavinsky' });
    expect(kavinsky).toHaveTextContent('you 60');
    expect(kavinsky).toHaveTextContent('bob 20');
    expect(within(screen.getByRole('region', { name: 'Only you' })).getByText('Timecop1983')).toBeInTheDocument();
    expect(within(screen.getByRole('region', { name: 'Only bob' })).getByText('Perturbator')).toBeInTheDocument();
  });

  it('gives each of you a half of the hour in the clock', async () => {
    const hours = (counts: Record<number, number>) => Array.from({ length: 24 }, (_, h) => counts[h] ?? 0);
    const clock = { you: hours({ 3: 4 }), partner: hours({ 3: 2, 7: 2 }) };
    stubFetch(() => Response.json({ ...data, clock }));
    const { container } = render(CompareView, { id: 3 });
    expect(await screen.findByRole('img', { name: 'Side-by-side 24-hour listening clock' })).toBeInTheDocument();
    const bars = (who: string) =>
      [...container.querySelectorAll(`.clk-${who}`)].map((path) => path.getAttribute('d'));
    const half = (hour: number, part: [number, number]) => dialSector(hour, 30, 82, 0.12, part);
    expect(bars('you')).toEqual([half(3, [0, 0.5])]);
    expect(bars('partner')).toEqual([half(3, [0.5, 1]), half(7, [0.5, 1])]);
  });

  it('parts the two halves of each hour with a hairline in the color of the card', async () => {
    const clock = { you: Array(24).fill(1), partner: Array(24).fill(1) };
    stubFetch(() => Response.json({ ...data, clock }));
    const { container } = render(CompareView, { id: 3 });
    const svg = await screen.findByRole('img', { name: 'Side-by-side 24-hour listening clock' });
    const gaps = [...container.querySelectorAll('.clk-gap')];
    expect(gaps).toHaveLength(24);
    // along the middle of the hour, over the whole ring
    const point = (radius: number) => dialPoint(3.5, radius).join(',');
    expect(gaps[3].getAttribute('d')).toBe(`M${point(30)} L${point(82)}`);
    // painted after the bars, or they would cover it
    const order = [...svg.querySelectorAll('path')];
    expect(order.indexOf(gaps[3] as SVGPathElement)).toBeGreaterThan(
      order.indexOf(svg.querySelectorAll<SVGPathElement>('.clk-you')[3])
    );
    const source = readFileSync('src/lib/components/CompareView.svelte', 'utf8');
    expect(source).toContain(
      '\n  .clk-gap {\n    stroke: var(--base);\n    stroke-width: 1px;\n    vector-effect: non-scaling-stroke;\n    pointer-events: none;\n  }\n'
    );
  });

  it('tells the two of you apart by accent and glow, both at full strength', () => {
    const source = readFileSync('src/lib/components/CompareView.svelte', 'utf8');
    for (const [selector, fill] of [
      ['.you', 'background: var(--accent)'],
      ['.them', 'background: var(--glow)'],
      ['.clk-you', 'fill: var(--accent)'],
      ['.clk-partner', 'fill: var(--glow)']
    ]) {
      expect(source).toContain(`\n  ${selector} {\n    ${fill};\n  }\n`);
    }
  });

  it('has no overlap figure when a side has no listens', async () => {
    stubFetch(() => Response.json({ ...data, overlap: null, listens: { you: 5, partner: 0 }, shared: [], shared_artists: 0 }));
    render(CompareView, { id: 3 });
    expect(await screen.findByText(/bob has no listens in this range/)).toBeInTheDocument();
    expect(screen.queryByText('0%')).toBeNull();
  });

  it('says when the comparison is gone', async () => {
    stubFetch(() => new Response('{}', { status: 404 }));
    render(CompareView, { id: 3 });
    expect(await screen.findByText(/no longer exists/)).toBeInTheDocument();
  });

  it('ends the comparison after confirming and goes back to the list', async () => {
    const seen = stubFetch((m) => (m === 'GET' ? Response.json(data) : undefined));
    render(CompareView, { id: 3 });
    await userEvent.click(await screen.findByRole('button', { name: 'End comparison' }));
    await userEvent.click(screen.getByRole('button', { name: 'End it for both of us' }));
    expect(seen).toContain('DELETE /comparisons/3');
    await vi.waitFor(() => expect(goto).toHaveBeenCalledWith('/compare'));
  });
});
