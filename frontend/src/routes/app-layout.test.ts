import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { createRawSnippet } from 'svelte';
import { get } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { auth } from '#lib/stores/auth.ts';
import { setUrl } from '#lib/test/pageState.ts';

const goto = vi.hoisted(() => vi.fn());
vi.mock('$app/state', async () => await import('#lib/test/pageState.ts'));
vi.mock('$app/navigation', () => ({ goto, onNavigate: vi.fn() }));

import AppLayout from './(app)/+layout.svelte';

const PAUL = { username: 'paul', timezone: 'UTC', is_admin: false, tidal_user_id: '1' };
const INVITE = '/compare/invite/abc';
const page = createRawSnippet(() => ({ render: () => '<p>The page</p>' }));

function setup() {
  const seen: string[] = [];
  let answer = (_: Response) => {};
  const me = new Promise<Response>((resolve) => (answer = resolve));
  vi.stubGlobal('fetch', vi.fn(async (input: string) => {
    seen.push(input);
    if (input === '/auth/me') return me;
    if (input.startsWith('/stats/history')) {
      return Response.json([{ period: '2026-01-01T00:00:00', count: 1 }]);
    }
    return new Response(null, { status: 404 });
  }));
  render(AppLayout, { children: page });
  const historyLoads = () => seen.filter((url) => url.startsWith('/stats/history')).length;
  return { answer, historyLoads };
}

const nextTask = () => new Promise((resolve) => setTimeout(resolve));
const rail = () => screen.queryByRole('navigation', { name: 'Sections' });

beforeEach(() => {
  sessionStorage.clear();
  goto.mockClear();
  setUrl(new URL('http://localhost/'));
});
afterEach(() => vi.unstubAllGlobals());

describe('app layout', () => {
  it('keeps the shell and its one history load while a known user is checked again', async () => {
    auth.set({ user: PAUL as never, loading: false });
    const { answer, historyLoads } = setup();
    const before = rail();
    expect(before).toBeInTheDocument();
    expect(screen.getByText('The page')).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).toBeNull();
    answer(Response.json(PAUL));
    await vi.waitFor(() => expect(get(auth).loading).toBe(false));
    await nextTask();
    expect(rail()).toBe(before);
    expect(historyLoads()).toBe(1);
  });

  it('ends on the landing page when the session of a known user is over', async () => {
    auth.set({ user: PAUL as never, loading: false });
    setup().answer(new Response(null, { status: 401 }));
    expect(await screen.findByRole('link', { name: /sign in with tidal/i })).toBeInTheDocument();
    expect(rail()).toBeNull();
  });

  it('shows Loading… until the user is known', async () => {
    auth.set({ user: null, loading: false });
    const { answer } = setup();
    expect(await screen.findByText('Loading…')).toBeInTheDocument();
    answer(Response.json(PAUL));
    await vi.waitFor(() => expect(rail()).toBeInTheDocument());
    expect(screen.queryByText('Loading…')).toBeNull();
  });

  it('offers another try when the sign-in cannot be checked', async () => {
    auth.set({ user: null, loading: true });
    setup().answer(new Response(null, { status: 503 }));
    const again = await screen.findByRole('button', { name: 'Try again' });
    expect(screen.queryByText('Loading…')).toBeNull();
    expect(screen.queryByRole('link', { name: /sign in with tidal/i })).toBeNull();
    vi.stubGlobal('fetch', vi.fn(async (input: string) =>
      input === '/auth/me' ? Response.json(PAUL) : new Response(null, { status: 404 })));
    await userEvent.click(again);
    await vi.waitFor(() => expect(rail()).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  });

  it('goes to a remembered invite once, and only after the check', async () => {
    sessionStorage.setItem('tw-after-login', INVITE);
    auth.set({ user: PAUL as never, loading: false });
    const { answer } = setup();
    await nextTask();
    expect(goto).not.toHaveBeenCalled();
    answer(Response.json(PAUL));
    await vi.waitFor(() => expect(goto).toHaveBeenCalledExactlyOnceWith(INVITE));
  });

  it('remembers an invite when the session of a known user is over', async () => {
    setUrl(new URL(INVITE, 'http://localhost'));
    auth.set({ user: PAUL as never, loading: false });
    setup().answer(new Response(null, { status: 401 }));
    expect(await screen.findByText(/invited you to compare/)).toBeInTheDocument();
    expect(sessionStorage.getItem('tw-after-login')).toBe(INVITE);
  });
});
