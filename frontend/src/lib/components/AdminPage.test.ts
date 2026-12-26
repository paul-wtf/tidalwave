import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import AdminPage from './AdminPage.svelte';
import { auth } from '#lib/stores/auth.ts';
import type { AdminUser, Allowlist } from '#lib/api/client.ts';
import { stubFetch, type Handler } from '#lib/test/stubFetch.ts';
import { titleHeads } from '#lib/test/titleHeads.ts';

const users: AdminUser[] = [
  { id: 1, username: 'paul', is_admin: true, tidal_linked: true, created_at: '2026-06-17T10:00:00Z',
    listens: 12345 },
  { id: 2, username: 'bob', is_admin: false, tidal_linked: false, created_at: '2026-10-01T10:00:00Z',
    listens: 0 }
];
const allowlist: Allowlist = {
  mode: 'allowlist',
  entries: [
    { email: 'carol@example.org', fixed: false, ignored: false, added_at: '2026-11-01T00:00:00Z' },
    { email: 'Dave@example.org', fixed: true, ignored: false, added_at: null },
    { email: 'legacyname', fixed: true, ignored: true, added_at: null }
  ]
};

function stub(handler: Handler) {
  return stubFetch((method, url, body) => {
    const res = handler(method, url, body);
    if (res) return res;
    if (url === '/auth/admin/users') return Response.json(users);
    if (url === '/auth/admin/allowlist' && method === 'GET') return Response.json(allowlist);
  });
}

describe('AdminPage', () => {
  beforeEach(() => {
    auth.set({ user: { username: 'paul', is_admin: true, timezone: 'UTC' } as never, loading: false });
  });

  it('opens with a title head', async () => {
    stub(() => undefined);
    const { container } = render(AdminPage);
    await screen.findByRole('listitem', { name: 'paul' });
    expect(titleHeads(container)).toEqual([{ eyebrow: 'admin', title: 'Admin' }]);
  });

  it('lists users with listens, their role and whether Tidal is connected', async () => {
    stub(() => undefined);
    render(AdminPage);
    const paul = await screen.findByRole('listitem', { name: 'paul' });
    expect(paul).toHaveTextContent('12,345 listens');
    expect(paul).toHaveTextContent('admin');
    expect(within(paul).getByText('Tidal')).toBeInTheDocument();
    expect(within(paul).queryByText('not connected')).toBeNull();
    const bob = screen.getByRole('listitem', { name: 'bob' });
    expect(within(bob).getByText('not connected')).toBeInTheDocument();
    expect(within(bob).queryByText('Tidal')).toBeNull();
    expect(screen.queryByText(/polled/i)).toBeNull();
    expect(screen.queryByText('disconnected')).toBeNull();
  });

  it('offers no delete button for yourself', async () => {
    stub(() => undefined);
    render(AdminPage);
    const paul = await screen.findByRole('listitem', { name: 'paul' });
    expect(within(paul).queryByRole('button', { name: /delete/i })).toBeNull();
    expect(within(screen.getByRole('listitem', { name: 'bob' }))
      .getByRole('button', { name: 'Delete' })).toBeInTheDocument();
  });

  it('deletes a user only after the name is typed', async () => {
    const seen = stub(() => undefined);
    render(AdminPage);
    const bob = await screen.findByRole('listitem', { name: 'bob' });
    await userEvent.click(within(bob).getByRole('button', { name: 'Delete' }));
    const confirm = within(bob).getByRole('button', { name: 'Delete bob for good' });
    expect(confirm).toBeDisabled();
    expect(bob).toHaveTextContent(/cannot be undone/);
    await userEvent.type(within(bob).getByLabelText('Type bob to confirm'), 'bob');
    await userEvent.click(confirm);
    expect(seen).toContain('DELETE /auth/admin/users/2');
    await vi.waitFor(() => expect(screen.queryByRole('listitem', { name: 'bob' })).toBeNull());
  });

  it('cancelling the deletion sends nothing', async () => {
    const seen = stub(() => undefined);
    render(AdminPage);
    const bob = await screen.findByRole('listitem', { name: 'bob' });
    await userEvent.click(within(bob).getByRole('button', { name: 'Delete' }));
    await userEvent.click(within(bob).getByRole('button', { name: 'Cancel' }));
    expect(within(bob).queryByLabelText('Type bob to confirm')).toBeNull();
    expect(seen.filter((s) => s.startsWith('DELETE'))).toEqual([]);
  });

  it('shows environment entries as fixed and the others as removable', async () => {
    const seen = stub(() => undefined);
    render(AdminPage);
    const dave = await screen.findByRole('listitem', { name: 'Dave@example.org' });
    expect(dave).toHaveTextContent('from TIDALWAVE_REGISTRATION_ALLOWLIST');
    expect(within(dave).queryByRole('button')).toBeNull();
    const carol = screen.getByRole('listitem', { name: 'carol@example.org' });
    await userEvent.click(within(carol).getByRole('button', { name: 'Remove' }));
    expect(seen).toContain('DELETE /auth/admin/allowlist/carol%40example.org');
    await vi.waitFor(() =>
      expect(screen.queryByRole('listitem', { name: 'carol@example.org' })).toBeNull()
    );
  });

  it('marks entries that are not email addresses as ignored', async () => {
    stub(() => undefined);
    render(AdminPage);
    const old = await screen.findByRole('listitem', { name: 'legacyname' });
    expect(within(old).getByText('ignored, not an email address')).toBeInTheDocument();
    const dave = screen.getByRole('listitem', { name: 'Dave@example.org' });
    expect(within(dave).queryByText('ignored, not an email address')).toBeNull();
  });

  it('adds an email address to the allowlist', async () => {
    const seen = stub((method, url, body) =>
      method === 'POST' && url === '/auth/admin/allowlist'
        ? Response.json(
            { email: JSON.parse(body!).email, fixed: false, ignored: false, added_at: '2026-11-12T00:00:00Z' },
            { status: 201 }
          )
        : undefined
    );
    render(AdminPage);
    await screen.findByRole('listitem', { name: 'Dave@example.org' });
    const field = screen.getByLabelText('Email address');
    expect(field).toHaveAttribute('type', 'email');
    await userEvent.type(field, 'erin@example.org');
    await userEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(seen).toContain('POST /auth/admin/allowlist');
    expect(await screen.findByRole('listitem', { name: 'erin@example.org' })).toBeInTheDocument();
    expect(screen.getByLabelText('Email address')).toHaveValue('');
  });

  it('says when an email address is already listed', async () => {
    stub((method) => (method === 'POST' ? new Response('{}', { status: 409 }) : undefined));
    render(AdminPage);
    await screen.findByRole('listitem', { name: 'Dave@example.org' });
    await userEvent.type(screen.getByLabelText('Email address'), 'dave@example.org');
    await userEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'dave@example.org is already on the allowlist.'
    );
  });

  it('says when the server does not take the address as an email', async () => {
    stub((method) => (method === 'POST' ? new Response('{}', { status: 422 }) : undefined));
    render(AdminPage);
    await screen.findByRole('listitem', { name: 'Dave@example.org' });
    await userEvent.type(screen.getByLabelText('Email address'), 'a@b');
    await userEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('That is not an email address.');
  });

  it('explains that the allowlist does nothing in open mode', async () => {
    stub((method, url) =>
      url === '/auth/admin/allowlist' && method === 'GET'
        ? Response.json({ mode: 'open', entries: [] })
        : undefined
    );
    render(AdminPage);
    expect(await screen.findByText(/Registration is open/)).toBeInTheDocument();
  });

  it('tells non-admins this page is not for them', async () => {
    stub(() => new Response('{}', { status: 403 }));
    render(AdminPage);
    expect(await screen.findByText('Only admins can see this page.')).toBeInTheDocument();
  });
});
