import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { get } from 'svelte/store';

vi.mock('$app/state', async () => await import('#lib/test/pageState.ts'));

import AccountPanel from './AccountPanel.svelte';
import Rail from './Rail.svelte';
import { auth } from '#lib/stores/auth.ts';
import { accountOpen, shareOpen } from '#lib/stores/shell.ts';
import { ownSections } from '#lib/sections.ts';
import { mockApi } from '#lib/test/mockApi.ts';
import type { Me } from '#lib/api/client.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';

const me = (over: Partial<Me> = {}): Me => ({
  username: 'paul', is_admin: false, timezone: 'UTC', tidal_user_id: '4711', ...over
});

const panel = () => screen.queryByRole('dialog', { name: 'Account' });

function renderOpen() {
  accountOpen.set(true);
  return render(AccountPanel);
}

beforeEach(() => {
  accountOpen.set(false);
  shareOpen.set(false);
});
afterEach(() => vi.useRealTimers());

describe('AccountPanel', () => {
  it('renders only while accountOpen is true and has no button of its own to open it', async () => {
    auth.set({ user: me(), loading: false });
    render(AccountPanel);
    expect(panel()).toBeNull();
    expect(screen.queryByRole('button')).toBeNull();
    accountOpen.set(true);
    expect(await screen.findByRole('dialog', { name: 'Account' })).toHaveFocus();
    accountOpen.set(false);
    await vi.waitFor(() => expect(panel()).toBeNull());
  });

  it('leaves a click on its opening button to that button', async () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    const opener = document.body.appendChild(document.createElement('button'));
    opener.dataset.opens = 'account';
    await userEvent.click(opener);
    expect(get(accountOpen)).toBe(true);
    opener.remove();
  });

  it('does not stay open for the next shell', () => {
    auth.set({ user: me(), loading: false });
    renderOpen().unmount();
    expect(get(accountOpen)).toBe(false);
  });

  it('leaves to the rail what the rail shows', () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    for (const name of ['Spellings', 'Import', 'Scrobbling']) {
      expect(screen.queryByRole('link', { name })).toBeNull();
    }
    expect(screen.queryByRole('button', { name: 'Share links' })).toBeNull();
    expect(screen.queryByRole('button', { name: /switch to|theme/i })).toBeNull();
  });

  it('has no sync controls', () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    expect(screen.queryByRole('button', { name: /sync/i })).toBeNull();
    expect(screen.queryByText(/synced|importing your history/i)).toBeNull();
  });

  it('shows the Tidal user id', () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    expect(screen.getByText('Tidal user 4711')).toBeInTheDocument();
  });

  it('says when no Tidal account is connected yet', () => {
    auth.set({ user: me({ tidal_user_id: null }), loading: false });
    renderOpen();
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
    renderOpen();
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
    renderOpen();
    await userEvent.type(screen.getByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Rename' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
    expect(get(auth).user?.username).toBe('paul');
  });

  it('keeps Rename disabled until the name changes', () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    expect(screen.getByRole('button', { name: 'Rename' })).toBeDisabled();
  });

  it('patches the timezone and updates the store', async () => {
    auth.set({ user: me(), loading: false });
    const { requests } = mockApi({ '/auth/me': me({ timezone: 'Europe/Berlin' }) });
    renderOpen();
    await userEvent.selectOptions(screen.getByLabelText('Timezone'), 'Europe/Berlin');
    expect(requests).toContainEqual({ method: 'PATCH', url: '/auth/me' });
    await vi.waitFor(() => expect(get(auth).user?.timezone).toBe('Europe/Berlin'));
  });

  it('logs out and clears the user', async () => {
    auth.set({ user: me(), loading: false });
    const seen = stubFetch(() => undefined);
    renderOpen();
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    expect(seen).toContain('POST /auth/logout');
    await vi.waitFor(() => expect(get(auth)).toEqual({ user: null, loading: false }));
  });

  it('resets the select and shows an alert when the timezone change fails', async () => {
    auth.set({ user: me(), loading: false });
    mockApi({});
    renderOpen();
    const select = screen.getByLabelText('Timezone') as HTMLSelectElement;
    await userEvent.selectOptions(select, 'Europe/Berlin');
    expect(await screen.findByRole('alert')).toHaveTextContent(/timezone/i);
    expect(select.value).toBe('UTC');
    expect(get(auth).user?.timezone).toBe('UTC');
  });

  it('shows an alert and keeps the user when logout fails', async () => {
    auth.set({ user: me(), loading: false });
    stubFetch(() => new Response(null, { status: 500 }));
    renderOpen();
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/log out/i);
    expect(get(auth).user?.username).toBe('paul');
  });

  it('links to the CSV and JSON export', () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    expect(screen.getByText('Export my data')).toBeInTheDocument();
    const csv = screen.getByRole('link', { name: 'CSV' });
    expect(csv).toHaveAttribute('href', '/auth/export?format=csv');
    expect(csv).toHaveAttribute('download');
    expect(screen.getByRole('link', { name: 'JSON' })).toHaveAttribute('href', '/auth/export?format=json');
    const merges = screen.getByRole('link', { name: 'Merges CSV' });
    expect(merges).toHaveAttribute('href', '/auth/export?format=csv&part=merges');
    expect(merges).toHaveAttribute('download');
  });

  it('asks for the username before it deletes the account', async () => {
    auth.set({ user: me(), loading: false });
    const seen = stubFetch(() => undefined);
    renderOpen();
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
    expect(seen).toEqual([]);

    await userEvent.click(confirm);
    expect(seen).toEqual(['DELETE /auth/me']);
    await vi.waitFor(() => expect(get(auth)).toEqual({ user: null, loading: false }));
  });

  it('backs out of the deletion with Cancel', async () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));
    await userEvent.type(screen.getByLabelText(/Type paul to confirm/), 'paul');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByLabelText(/Type paul to confirm/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));
    expect(screen.getByLabelText(/Type paul to confirm/)).toHaveValue('');
    expect(panel()).toBeInTheDocument();
  });

  it('forgets a half confirmed deletion when it closes', async () => {
    auth.set({ user: me(), loading: false });
    renderOpen();
    await userEvent.click(screen.getByRole('button', { name: 'Delete account' }));
    await userEvent.keyboard('{Escape}');
    accountOpen.set(true);
    expect(await screen.findByRole('button', { name: 'Delete account' })).toBeInTheDocument();
    expect(screen.queryByLabelText(/Type paul to confirm/)).not.toBeInTheDocument();
  });

  it('keeps the user and shows an alert when the deletion fails', async () => {
    auth.set({ user: me(), loading: false });
    stubFetch(() => new Response(null, { status: 500 }));
    renderOpen();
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
    renderOpen();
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
    renderOpen();
    await userEvent.type(screen.getByLabelText('Discord webhook URL'), 'https://example.com/hook');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('https://discord.com/api/webhooks/');
  });

  it('sends a test message and reports the outcome', async () => {
    auth.set({ user: me({ weekly_report_webhook: 'https://discord.com/api/webhooks/1234…/…wxyz' }), loading: false });
    let answer = 204;
    const seen = stubFetch(() => new Response(null, { status: answer }));
    renderOpen();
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
    renderOpen();
    await userEvent.click(screen.getByRole('button', { name: 'Remove' }));
    expect(seen).toContain('DELETE /auth/me/webhook');
    expect(await screen.findByLabelText('Discord webhook URL')).toBeInTheDocument();
    expect(panel()).toBeInTheDocument();
  });
});

describe('AccountPanel opened from the rail', () => {
  const name = () => screen.getByRole('button', { name: 'paul' });

  async function openFromRail() {
    auth.set({ user: me(), loading: false });
    render(Rail, { links: ownSections(false), user: { username: 'paul' } });
    render(AccountPanel);
    await userEvent.click(name());
    expect(await screen.findByRole('dialog', { name: 'Account' })).toHaveFocus();
  }

  it('closes on a second click on the name and stays closed', async () => {
    await openFromRail();
    await userEvent.click(name());
    expect(get(accountOpen)).toBe(false);
    await vi.waitFor(() => expect(panel()).toBeNull());
  });

  it.each([
    ['Escape', () => userEvent.keyboard('{Escape}')],
    ['a click outside', () => userEvent.click(document.body)]
  ])('closes on %s and gives the focus back to the name', async (_, leave) => {
    await openFromRail();
    await leave();
    expect(get(accountOpen)).toBe(false);
    expect(name()).toHaveFocus();
  });

  it('leaves the focus on what was clicked outside', async () => {
    await openFromRail();
    const search = screen.getByRole('combobox', { name: 'Search' });
    await userEvent.click(search);
    expect(get(accountOpen)).toBe(false);
    expect(search).toHaveFocus();
  });

  it('gives way to the share panel', async () => {
    await openFromRail();
    const share = screen.getByRole('button', { name: 'Share links' });
    await userEvent.click(share);
    expect(get(accountOpen)).toBe(false);
    expect(get(shareOpen)).toBe(true);
    expect(share).toHaveFocus();
  });
});
