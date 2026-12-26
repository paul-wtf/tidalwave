import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach } from 'vitest';
import ScrobblingPage from './ScrobblingPage.svelte';
import { mockApi } from '#lib/test/mockApi.ts';
import { titleHeads } from '#lib/test/titleHeads.ts';
import { auth } from '#lib/stores/auth.ts';

const token = (id: number, extra: Record<string, unknown> = {}) => ({
  id, label: null, created_at: '2026-12-01T10:00:00+00:00', last_used_at: null, ...extra
});

describe('ScrobblingPage', () => {
  beforeEach(() => {
    auth.set({ user: { username: 'paul', timezone: 'UTC' } as never, loading: false });
  });

  it('opens with a title head', () => {
    mockApi({ '/auth/scrobble-tokens': [] });
    const { container } = render(ScrobblingPage);
    expect(titleHeads(container)).toEqual([{ eyebrow: 'your data', title: 'Scrobbling' }]);
    expect(screen.getByText(/^Scrobblers send your plays/).closest('header.page-head')).not.toBeNull();
  });

  it('shows both server addresses from the current origin', async () => {
    mockApi({ '/auth/scrobble-tokens': [] });
    render(ScrobblingPage);
    expect(screen.getByText(`${location.origin}/listenbrainz/`)).toBeInTheDocument();
    expect(screen.getByText(`${location.origin}/listenbrainz`)).toBeInTheDocument();
    expect(screen.getByText('Pano Scrobbler (Android)')).toBeInTheDocument();
    expect(screen.getByText('TidaLuna (Tidal desktop)')).toBeInTheDocument();
  });

  it('lists tokens with label and use', async () => {
    mockApi({
      '/auth/scrobble-tokens': [
        token(2, { label: 'Phone', last_used_at: '2026-12-08T09:30:00+00:00' }),
        token(1)
      ]
    });
    render(ScrobblingPage);
    expect(await screen.findByText('Phone')).toBeInTheDocument();
    expect(screen.getByText('Unnamed')).toBeInTheDocument();
    expect(screen.getByText('Never used')).toBeInTheDocument();
    expect(screen.getByText(/Last used 8 Dec 2026/)).toBeInTheDocument();
  });

  it('creates a token and shows it once', async () => {
    const m = mockApi({
      '/auth/scrobble-tokens': [],
      'POST /auth/scrobble-tokens': { ...token(3, { label: 'PC' }), token: 'secret-uuid' }
    });
    render(ScrobblingPage);
    await userEvent.type(screen.getByPlaceholderText('PC, Phone…'), 'PC');
    await userEvent.click(screen.getByRole('button', { name: 'Create token' }));

    expect(await screen.findByText('secret-uuid')).toBeInTheDocument();
    expect(
      screen.getByText('This token is shown once. Store it in your scrobbler now.')
    ).toBeInTheDocument();
    expect(JSON.parse(m.bodies['POST /auth/scrobble-tokens'])).toEqual({ label: 'PC' });
    const list = screen.getByRole('list', { name: 'Tokens' });
    expect(within(list).getByText('PC')).toBeInTheDocument();
    expect(within(list).queryByText('secret-uuid')).toBeNull();
  });

  it('sends no label when the field is empty', async () => {
    const m = mockApi({
      '/auth/scrobble-tokens': [],
      'POST /auth/scrobble-tokens': { ...token(4), token: 't' }
    });
    render(ScrobblingPage);
    await userEvent.click(screen.getByRole('button', { name: 'Create token' }));
    await screen.findByText('t');
    expect(JSON.parse(m.bodies['POST /auth/scrobble-tokens'])).toEqual({ label: null });
  });

  it('revokes a token and removes its row', async () => {
    const m = mockApi({
      '/auth/scrobble-tokens': [token(5, { label: 'Old PC' })],
      'DELETE /auth/scrobble-tokens/5': {}
    });
    render(ScrobblingPage);
    await screen.findByText('Old PC');
    await userEvent.click(screen.getByRole('button', { name: 'Revoke Old PC' }));
    await waitFor(() => expect(screen.queryByText('Old PC')).toBeNull());
    expect(m.requests).toContainEqual({ method: 'DELETE', url: '/auth/scrobble-tokens/5' });
  });
});
