const TEXTS: Record<string, (tidalId: string | null) => string> = {
  denied: () => 'Tidal sign-in was cancelled.',
  expired: () => 'That sign-in took too long or started in another browser. Please try again.',
  tidal: () => 'Tidal could not be reached to finish signing in. Please try again in a moment.',
  not_allowed: (id) =>
    `Your Tidal account is not on this tidalwave's allowlist. If you already have a profile here, ask the admin to connect it to ${id ? `Tidal user ${id}` : 'this Tidal account'}.`,
  in_use: () =>
    'That Tidal account already belongs to another profile with listening data, so it cannot be connected to this one.'
};

/**
 * The message for the `login_error` the sign-in callback put in the address,
 * once: the parameters are removed from the address as they are read.
 */
export function takeLoginError(): string | null {
  const params = new URLSearchParams(window.location.search);
  const code = params.get('login_error');
  if (code == null) return null;
  const text = TEXTS[code]?.(params.get('tidal_id')) ?? null;
  params.delete('login_error');
  params.delete('tidal_id');
  const rest = params.toString();
  window.history.replaceState(
    window.history.state,
    '',
    window.location.pathname + (rest ? `?${rest}` : '') + window.location.hash
  );
  return text;
}
