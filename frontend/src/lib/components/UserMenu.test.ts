import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi, afterEach } from 'vitest';
import { get } from 'svelte/store';
import UserMenu from './UserMenu.svelte';
import { auth } from '#lib/stores/auth.ts';
import { mockApi } from '#lib/test/mockApi.ts';
import type { Me } from '#lib/api/client.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';
import { compactHeaderOn } from '#lib/test/compactHeader.ts';
import { shareOpen } from '#lib/stores/header.ts';
import { theme } from '#lib/stores/theme.ts';

const me = (over: Partial<Me> = {}): Me => ({
  username: 'paul', is_admin: false, timezone: 'UTC', tidal_user_id: '4711', ...over
});

afterEach(() => vi.useRealTimers());

describe('UserMenu', () => {
  it('has no sync controls', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.queryByRole('button', { name: /sync/i })).toBeNull();
    expect(screen.queryByText(/synced|importing your history/i)).toBeNull();
  });

  it('shows the Tidal user id', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.getByText('Tidal user 4711')).toBeInTheDocument();
  });

  it('says when no Tidal account is connected yet', async () => {
    auth.set({ user: me({ tidal_user_id: null }), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.getByText('Not connected to Tidal yet')).toBeInTheDocument();
  });

  it('renames the user and updates the store', async () => {
    auth.set({ user: me(), loading: false });
    const seen = stubFetch((method, url, body) => {
      if (method === 'PATCH' && url === '/auth/me/username') {
        expect(JSON.parse(body!)).toEqual({ username: 'paula' });
        return Response.json(me({ username: 'paula' }));
      }
    });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    const field = screen.getByLabelText('Name');
    expect(field).toHaveValue('paul');
    await userEvent.clear(field);
    await userEvent.type(field, 'paula');
    await userEvent.click(screen.getByRole('button', { name: 'Rename' }));
    expect(seen).toContain('PATCH /auth/me/username');
    await vi.waitFor(() => expect(get(auth).user?.username).toBe('paula'));
  });

  it.each([
    [409, 'That name is taken.'],
    [422, 'Use 2 to 30 letters, digits, dots, dashes or underscores.']
  ])('explains a %s answer to the rename', async (status, text) => {
    auth.set({ user: me(), loading: false });
    stubFetch(() => new Response('{}', { status }));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.type(screen.getByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Rename' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
    expect(get(auth).user?.username).toBe('paul');
  });

  it('keeps Rename disabled until the name changes', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.getByRole('button', { name: 'Rename' })).toBeDisabled();
  });

  it('links to the scrobbling page', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.getByRole('link', { name: 'Scrobbling' })).toHaveAttribute('href', '/scrobbling');
  });

  it('closes on Escape', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    const btn = screen.getByRole('button', { name: /paul/ });
    await userEvent.click(btn);
    expect(btn).toHaveAttribute('aria-expanded', 'true');
    await userEvent.keyboard('{Escape}');
    expect(btn).toHaveAttribute('aria-expanded', 'false');
  });

  it('patches the timezone and updates the store', async () => {
    auth.set({ user: me(), loading: false });
    const { requests } = mockApi({ '/auth/me': me({ timezone: 'Europe/Berlin' }) });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.selectOptions(screen.getByLabelText('Timezone'), 'Europe/Berlin');
    expect(requests).toContainEqual({ method: 'PATCH', url: '/auth/me' });
    await vi.waitFor(() => expect(get(auth).user?.timezone).toBe('Europe/Berlin'));
  });

  it('logs out and clears the user', async () => {
    auth.set({ user: me(), loading: false });
    const { requests } = mockApi({});
    vi.stubGlobal('fetch', vi.fn(async (u: string, init?: RequestInit) => {
      requests.push({ method: init?.method ?? 'GET', url: String(u) });
      return new Response(null, { status: 204 });
    }));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    expect(requests).toContainEqual({ method: 'POST', url: '/auth/logout' });
    await vi.waitFor(() => expect(get(auth)).toEqual({ user: null, loading: false }));
  });
  it('resets the select and shows an alert when the timezone change fails', async () => {
    auth.set({ user: me(), loading: false });
    mockApi({});
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    const select = screen.getByLabelText('Timezone') as HTMLSelectElement;
    await userEvent.selectOptions(select, 'Europe/Berlin');
    expect(await screen.findByRole('alert')).toHaveTextContent(/timezone/i);
    expect(select.value).toBe('UTC');
    expect(get(auth).user?.timezone).toBe('UTC');
  });

  it('shows an alert and keeps the user when logout fails', async () => {
    auth.set({ user: me(), loading: false });
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/log out/i);
    expect(get(auth).user?.username).toBe('paul');
  });

  it('links to the CSV and JSON export', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.getByText('Export my data')).toBeInTheDocument();
    const csv = screen.getByRole('link', { name: 'CSV' });
    expect(csv).toHaveAttribute('href', '/auth/export?format=csv');
    expect(csv).toHaveAttribute('download');
    expect(screen.getByRole('link', { name: 'JSON' })).toHaveAttribute('href', '/auth/export?format=json');
    const merges = screen.getByRole('link', { name: 'Merges CSV' });
    expect(merges).toHaveAttribute('href', '/auth/export?format=csv&part=merges');
    expect(merges).toHaveAttribute('download');
  });

  it('links to the spellings and import pages', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.getByRole('link', { name: 'Spellings' })).toHaveAttribute('href', '/spellings');
    expect(screen.getByRole('link', { name: 'Import' })).toHaveAttribute('href', '/import');
  });

  it('asks for the username before it deletes the account', async () => {
    auth.set({ user: me(), loading: false });
    const requests: { method: string; url: string }[] = [];
    vi.stubGlobal('fetch', vi.fn(async (u: string, init?: RequestInit) => {
      requests.push({ method: init?.method ?? 'GET', url: String(u) });
      return new Response(null, { status: 204 });
    }));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    expect(screen.queryByLabelText(/Type paul to confirm/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));

    expect(screen.getByText(/all your listens, your share links and your comparisons/)).toBeInTheDocument();
    expect(screen.getByText(/Your Tidal account stays as it is/)).toBeInTheDocument();
    const confirm = screen.getByRole('button', { name: 'Delete account for good' });
    expect(confirm).toBeDisabled();
    const field = screen.getByLabelText(/Type paul to confirm/);
    await userEvent.type(field, 'Paul');
    expect(confirm).toBeDisabled();
    await userEvent.clear(field);
    await userEvent.type(field, 'paul');
    expect(confirm).toBeEnabled();
    expect(requests).toEqual([]);

    await userEvent.click(confirm);
    expect(requests).toEqual([{ method: 'DELETE', url: '/auth/me' }]);
    await vi.waitFor(() => expect(get(auth)).toEqual({ user: null, loading: false }));
  });

  it('backs out of the deletion with Cancel', async () => {
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));
    await userEvent.type(screen.getByLabelText(/Type paul to confirm/), 'paul');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByLabelText(/Type paul to confirm/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));
    expect(screen.getByLabelText(/Type paul to confirm/)).toHaveValue('');
  });

  it('keeps the user and shows an alert when the deletion fails', async () => {
    auth.set({ user: me(), loading: false });
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));
    await userEvent.type(screen.getByLabelText(/Type paul to confirm/), 'paul');
    await userEvent.click(screen.getByRole('button', { name: 'Delete account for good' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/delete/i);
    expect(get(auth).user?.username).toBe('paul');
  });

  it('saves a Discord webhook and then shows it only masked', async () => {
    auth.set({ user: me(), loading: false });
    const masked = 'https://discord.com/api/webhooks/1234…/…wxyz';
    const seen = stubFetch((m, url, body) => {
      if (m === 'PUT' && url === '/auth/me/webhook') {
        expect(JSON.parse(body!)).toEqual({ url: 'https://discord.com/api/webhooks/123456/secretwxyz' });
        return Response.json(me({ weekly_report_webhook: masked }));
      }
    });
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.type(screen.getByLabelText('Discord webhook URL'), 'https://discord.com/api/webhooks/123456/secretwxyz');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(seen).toContain('PUT /auth/me/webhook');
    expect(await screen.findByText(masked)).toBeInTheDocument();
    expect(screen.queryByLabelText('Discord webhook URL')).toBeNull();
    expect(get(auth).user?.weekly_report_webhook).toBe(masked);
  });

  it('says what a webhook URL must look like when the server refuses it', async () => {
    auth.set({ user: me(), loading: false });
    stubFetch(() => new Response('{}', { status: 422 }));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.type(screen.getByLabelText('Discord webhook URL'), 'https://example.com/hook');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('https://discord.com/api/webhooks/');
  });

  it('sends a test message and reports the outcome', async () => {
    auth.set({ user: me({ weekly_report_webhook: 'https://discord.com/api/webhooks/1234…/…wxyz' }), loading: false });
    let answer = 204;
    const seen = stubFetch(() => new Response(null, { status: answer }));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Send test' }));
    expect(seen).toContain('POST /auth/me/webhook/test');
    expect(await screen.findByRole('status')).toHaveTextContent('Test message sent.');
    answer = 502;
    await userEvent.click(screen.getByRole('button', { name: 'Send test' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Discord did not take the test message.');
  });

  it('removes the webhook', async () => {
    auth.set({ user: me({ weekly_report_webhook: 'https://discord.com/api/webhooks/1234…/…wxyz' }), loading: false });
    const seen = stubFetch((m) => (m === 'DELETE' ? Response.json(me({ weekly_report_webhook: null })) : undefined));
    render(UserMenu);
    await userEvent.click(screen.getByRole('button', { name: /paul/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Remove' }));
    expect(seen).toContain('DELETE /auth/me/webhook');
    expect(await screen.findByLabelText('Discord webhook URL')).toBeInTheDocument();
  });
});

describe('UserMenu in the compact header', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    shareOpen.set(false);
  });

  it('is a round button with the initial, still named after the user', () => {
    compactHeaderOn();
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    const button = screen.getByRole('button', { name: 'paul' });
    expect(button).toHaveClass('compact');
    expect(button.querySelector('[aria-hidden="true"]')).toHaveTextContent('P');
  });

  it('holds the theme switch and the share links that the header has no room for', async () => {
    compactHeaderOn();
    const user = userEvent.setup();
    theme.set('mocha');
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    await user.click(screen.getByRole('button', { name: 'paul' }));

    await user.click(screen.getByRole('button', { name: 'Switch to Latte' }));
    expect(get(theme)).toBe('latte');
    expect(screen.getByRole('button', { name: 'Switch to Mocha' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Share links' }));
    expect(get(shareOpen)).toBe(true);
    expect(screen.getByRole('button', { name: 'paul' })).toHaveAttribute('aria-expanded', 'false');
  });

  it('leaves both out where the header shows them itself', async () => {
    const user = userEvent.setup();
    auth.set({ user: me(), loading: false });
    render(UserMenu);
    expect(screen.getByRole('button', { name: 'paul' })).not.toHaveClass('compact');
    await user.click(screen.getByRole('button', { name: 'paul' }));
    expect(screen.queryByRole('button', { name: /switch to/i })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Share links' })).toBeNull();
  });
});
