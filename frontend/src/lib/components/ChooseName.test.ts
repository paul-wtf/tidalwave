import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';
import ChooseName from './ChooseName.svelte';
import { auth } from '#lib/stores/auth.ts';
import type { Me } from '#lib/api/client.ts';
import { stubFetch } from '#lib/test/stubFetch.ts';

const me: Me = { username: 'paula', is_admin: false, timezone: 'UTC', tidal_user_id: '77' };

describe('ChooseName', () => {
  beforeEach(() => auth.set({ user: null, loading: false }));

  it('prefills the suggested name and explains the name rules', () => {
    render(ChooseName, { suggestedName: 'Paula' });
    expect(screen.getByRole('heading', { name: 'Choose your name' })).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toHaveValue('Paula');
    expect(
      screen.getByText('2 to 30 letters, digits, dots, dashes or underscores. It shows on pages you share.')
    ).toBeInTheDocument();
  });

  it('points existing users to the browser they used before', () => {
    render(ChooseName, { suggestedName: 'Paula' });
    expect(
      screen.getByText(
        'Already used tidalwave before signing in with Tidal? Open it in the browser you used then and connect your Tidal account from there, or ask the admin.'
      )
    ).toBeInTheDocument();
  });

  it('registers the name and loads the new session', async () => {
    const seen = stubFetch((method, url, body) => {
      if (method === 'POST' && url === '/auth/register') {
        expect(JSON.parse(body!)).toEqual({ username: 'paula_t' });
        return Response.json(me, { status: 201 });
      }
      if (url === '/auth/me') return Response.json(me);
    });
    render(ChooseName, { suggestedName: 'Paula' });
    const field = screen.getByLabelText('Name');
    await userEvent.clear(field);
    await userEvent.type(field, 'paula_t');
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }));
    await vi.waitFor(() => expect(get(auth).user?.username).toBe('paula'));
    expect(seen).toContain('POST /auth/register');
  });

  it('says when the name is taken', async () => {
    stubFetch(() => new Response('{}', { status: 409 }));
    render(ChooseName, { suggestedName: 'Paula' });
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('That name is taken.');
    expect(get(auth).user).toBeNull();
  });

  it('says when the name is invalid', async () => {
    stubFetch(() => new Response('{}', { status: 422 }));
    render(ChooseName, { suggestedName: 'Paula' });
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Use 2 to 30 letters, digits, dots, dashes or underscores.'
    );
  });

  it('says so when the registration cannot be completed', async () => {
    stubFetch(() => new Response('{}', { status: 404 }));
    render(ChooseName, { suggestedName: 'Paula' });
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/sign in with Tidal again/i);
  });
});
