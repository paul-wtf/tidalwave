import { render, screen } from '@testing-library/svelte';
import { describe, it, expect } from 'vitest';
import ConnectTidalBanner from './ConnectTidalBanner.svelte';
import { auth } from '#lib/stores/auth.ts';
import type { Me } from '#lib/api/client.ts';

const me = (tidal_user_id: string | null): Me => ({
  username: 'paul', is_admin: false, timezone: 'UTC', tidal_user_id
});

describe('ConnectTidalBanner', () => {
  it('asks a profile without a Tidal account to connect one', () => {
    auth.set({ user: me(null), loading: false });
    render(ConnectTidalBanner);
    expect(screen.getByText('Connect your Tidal account to keep signing in.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Connect Tidal' })).toHaveAttribute(
      'href', '/auth/login?intent=attach'
    );
  });

  it('renders nothing once a Tidal account is connected', () => {
    auth.set({ user: me('123'), loading: false });
    render(ConnectTidalBanner);
    expect(screen.queryByText(/Connect your Tidal account/)).toBeNull();
  });

  it('renders nothing without a user', () => {
    auth.set({ user: null, loading: false });
    render(ConnectTidalBanner);
    expect(screen.queryByText(/Connect your Tidal account/)).toBeNull();
  });
});
