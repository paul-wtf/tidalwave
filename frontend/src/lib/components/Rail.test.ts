import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { setUrl } from '#lib/test/pageState.ts';

vi.mock('$app/state', async () => await import('#lib/test/pageState.ts'));

import Rail from './Rail.svelte';
import { CHAPTERS, DATA_LINKS, ownSections, sharedSections } from '#lib/sections.ts';
import { auth } from '#lib/stores/auth.ts';
import { accountOpen, shareOpen } from '#lib/stores/shell.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';

const user = { username: 'paul' };
const own = { links: ownSections(true), data: DATA_LINKS, user };
const shared = { links: sharedSections('tok', 2026), token: 'tok' };

/** Keeps jsdom from trying to leave the page when a link is clicked. */
const stay = (link: HTMLElement) => link.addEventListener('click', (e) => e.preventDefault());

describe('Rail', () => {
  beforeEach(() => {
    setUrl(new URL('http://localhost/'));
    shareOpen.set(false);
    accountOpen.set(false);
  });

  it('marks the current section', () => {
    setUrl(new URL('http://localhost/artists'));
    render(Rail, own);
    expect(screen.getByRole('link', { name: 'Artists' })).toHaveAttribute('aria-current', 'page');
    const marked = screen.getAllByRole('link').filter((a) => a.hasAttribute('aria-current'));
    expect(marked).toHaveLength(1);
  });

  it('shows Admin, your data and the account for an admin', () => {
    render(Rail, own);
    const sections = screen.getByRole('navigation', { name: 'Sections' });
    expect(within(sections).getByRole('link', { name: 'Admin' })).toHaveAttribute('href', '/admin');
    const data = screen.getByRole('navigation', { name: 'Your data' });
    expect(within(data).getAllByRole('link').map((a) => a.textContent?.trim()))
      .toEqual(['Import', 'Scrobbling', 'Spellings']);
    expect(within(data).getByRole('button', { name: 'Share links' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'paul' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Toggle theme' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'tidalwave' })).toHaveAttribute('href', '/');
    expect(screen.queryByRole('button', { name: 'Log out' })).toBeNull();
  });

  it('opens the share panel and the account panel', async () => {
    const onnavigate = vi.fn();
    render(Rail, { ...own, onnavigate });
    const share = screen.getByRole('button', { name: 'Share links' });
    await userEvent.click(share);
    expect(get(shareOpen)).toBe(true);
    expect(share).toHaveAttribute('aria-expanded', 'true');
    expect(share).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'paul' }));
    expect(get(accountOpen)).toBe(true);
    expect(onnavigate).toHaveBeenCalledTimes(2);
  });

  it('the shared variant has no account and no data links', () => {
    render(Rail, shared);
    expect(screen.queryByRole('link', { name: 'Import' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Share links' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'paul' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Toggle theme' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '2026' })).toHaveAttribute('href', '/s/tok/year/2026');
  });

  it('the sheet variant offers Log out and reports navigation', async () => {
    const onnavigate = vi.fn();
    render(Rail, { ...own, sheet: true, onnavigate });
    expect(screen.getByRole('button', { name: 'Log out' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'tidalwave' })).toBeNull();
    const artists = screen.getByRole('link', { name: 'Artists' });
    stay(artists);
    await userEvent.click(artists);
    expect(onnavigate).toHaveBeenCalledTimes(1);
  });

  it('logs out from the sheet', async () => {
    auth.set({ user: { username: 'paul' } as never, loading: false });
    const seen = stubFetch(() => undefined);
    render(Rail, { ...own, sheet: true });
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    expect(seen).toContain('POST /auth/logout');
    await vi.waitFor(() => expect(get(auth)).toEqual({ user: null, loading: false }));
  });

  it('says so in the sheet when logging out fails', async () => {
    auth.set({ user: { username: 'paul' } as never, loading: false });
    stubFetch(() => new Response(null, { status: 500 }));
    render(Rail, { ...own, sheet: true });
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not log out.');
    expect(get(auth).user?.username).toBe('paul');
  });

  it('shows sub-links under the current section', async () => {
    setUrl(new URL('http://localhost/insights'));
    const onnavigate = vi.fn();
    render(Rail, { ...own, sub: CHAPTERS, onnavigate });
    const hrefs = screen.getAllByRole('link').map((a) => a.getAttribute('href'));
    const at = hrefs.indexOf('/insights');
    expect(hrefs.slice(at, at + 5)).toEqual(['/insights', '#time', '#taste', '#marks', '/year']);
    await userEvent.click(screen.getByRole('link', { name: 'Time' }));
    expect(onnavigate).toHaveBeenCalledTimes(1);
  });
});
