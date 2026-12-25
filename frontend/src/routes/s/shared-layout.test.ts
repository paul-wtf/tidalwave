import { render, screen } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { describe, it, expect, vi } from 'vitest';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';

vi.mock('$app/state', () => ({ page: { url: new URL('http://localhost/s/tok') } }));
vi.mock('$app/navigation', () => ({ goto: vi.fn(), onNavigate: vi.fn() }));

import SharedLayout from './[token]/+layout.svelte';

describe('shared layout', () => {
  it('links to the review of the latest year the share covers', async () => {
    stubFetch((_, url) =>
      url === '/shared/tok/years' ? Response.json([{ year: 2025, listens: 9 }]) : undefined
    );
    render(SharedLayout, { data: { token: 'tok' } });
    expect(await screen.findByRole('link', { name: '2025' })).toHaveAttribute('href', '/s/tok/year/2025');
  });

  it('has no year link when the share covers no whole year', async () => {
    const seen = stubFetch((_, url) => (url === '/shared/tok/years' ? Response.json([]) : undefined));
    render(SharedLayout, { data: { token: 'tok' } });
    await vi.waitFor(() => expect(seen).toContain('GET /shared/tok/years'));
    expect(screen.queryByRole('link', { name: /^\d{4}$/ })).toBeNull();
    expect(screen.getByRole('link', { name: 'Insights' })).toBeInTheDocument();
  });

  it('forgets the narrowed range and the scope of another share', async () => {
    stubFetch(() => new Response(null, { status: 404 }));
    const november = { from: '2026-11-01', to: '2026-11-30' };
    sharedRange.set(november);
    const { rerender } = render(SharedLayout, { data: { token: 'tok' } });
    expect(get(sharedRange)).toBeNull();
    sharedRange.set(november);
    sharedScope.set({ span: november, tz: 'UTC' });
    await rerender({ data: { token: 'other' } });
    expect(get(sharedRange)).toBeNull();
    expect(get(sharedScope)).toBeNull();
  });
});
