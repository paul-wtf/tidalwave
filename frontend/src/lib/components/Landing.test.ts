import { render, screen } from '@testing-library/svelte';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import Landing from './Landing.svelte';
import { stubFetch } from '#lib/test/stubFetch.ts';

const notFound = (url: string) => (url === '/auth/pending' ? new Response('{}', { status: 404 }) : undefined);

function visit(search: string) {
  window.history.replaceState(null, '', `/${search}`);
}

describe('Landing', () => {
  beforeEach(() => stubFetch((_m, url) => notFound(url)));
  afterEach(() => visit(''));

  it('offers to sign in with Tidal', async () => {
    render(Landing);
    expect(screen.getByText('Tidal · listening stats')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Your Tidal listening, tracked.' })).toBeInTheDocument();
    expect(screen.getByText(/TidaLuna on the desktop, Pano Scrobbler on Android/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Sign in with Tidal' })).toHaveAttribute('href', '/auth/login');
    await vi.waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
  });

  it.each([
    ['denied', 'Tidal sign-in was cancelled.'],
    ['expired', 'That sign-in took too long or started in another browser. Please try again.'],
    ['tidal', 'Tidal could not be reached to finish signing in. Please try again in a moment.'],
    [
      'in_use',
      'That Tidal account already belongs to another profile with listening data, so it cannot be connected to this one.'
    ]
  ])('explains login_error=%s', (code, text) => {
    visit(`?login_error=${code}`);
    render(Landing);
    expect(screen.getByRole('alert')).toHaveTextContent(text);
  });

  it('names the Tidal user when the account is not on the allowlist', () => {
    visit('?login_error=not_allowed&tidal_id=424242');
    render(Landing);
    expect(screen.getByRole('alert')).toHaveTextContent(
      "Your Tidal account is not on this tidalwave's allowlist. If you already have a profile here, ask the admin to connect it to Tidal user 424242."
    );
  });

  it('removes the error from the address bar', () => {
    visit('?login_error=not_allowed&tidal_id=424242');
    render(Landing);
    expect(window.location.search).toBe('');
  });

  it('shows the error above the sign-in button', () => {
    visit('?login_error=denied');
    render(Landing);
    const alert = screen.getByRole('alert');
    const button = screen.getByRole('link', { name: 'Sign in with Tidal' });
    expect(alert.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('shows the name form instead of the button when a registration is waiting', async () => {
    stubFetch((_m, url) =>
      url === '/auth/pending' ? Response.json({ suggested_name: 'Paula', tidal_user_id: '9' }) : undefined
    );
    render(Landing);
    expect(await screen.findByLabelText('Name')).toHaveValue('Paula');
    expect(screen.queryByRole('link', { name: 'Sign in with Tidal' })).toBeNull();
  });
});
