<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type PendingRegistration } from '#lib/api/client.ts';
  import ConnectButton from './ConnectButton.svelte';
  import ChooseName from './ChooseName.svelte';

  const ERRORS: Record<string, (tidalId: string | null) => string> = {
    denied: () => 'Tidal sign-in was cancelled.',
    expired: () => 'That sign-in took too long or started in another browser. Please try again.',
    tidal: () => 'Tidal could not be reached to finish signing in. Please try again in a moment.',
    not_allowed: (id) =>
      `Your Tidal account is not on this tidalwave's allowlist. If you already have a profile here, ask the admin to connect it to ${id ? `Tidal user ${id}` : 'this Tidal account'}.`,
    in_use: () =>
      'That Tidal account already belongs to another profile with listening data, so it cannot be connected to this one.'
  };

  let notice = $state<string | null>(null);
  let pending = $state<PendingRegistration | null>(null);

  onMount(() => {
    const params = new URLSearchParams(window.location.search);
    const code = params.get('login_error');
    if (code) {
      notice = ERRORS[code]?.(params.get('tidal_id')) ?? null;
      params.delete('login_error');
      params.delete('tidal_id');
      const rest = params.toString();
      window.history.replaceState(
        window.history.state,
        '',
        window.location.pathname + (rest ? `?${rest}` : '') + window.location.hash
      );
    }
    api.pending().then((p) => (pending = p), () => {});
  });
</script>

<div class="landing">
  <p class="eyebrow">Tidal · listening stats</p>
  <h1>Your Tidal listening, tracked.</h1>
  <p class="lede">
    Sign in with your Tidal account. Your plays reach tidalwave through a scrobbler: TidaLuna on the
    desktop, Pano Scrobbler on Android, or an import of your history.
  </p>
  {#if notice}<p class="notice" role="alert">{notice}</p>{/if}
  {#if pending}
    <ChooseName suggestedName={pending.suggested_name} />
  {:else}
    <ConnectButton />
  {/if}
</div>

<style>
  .landing {
    max-width: 720px;
    margin: 0 auto;
    text-align: center;
    padding: clamp(3.5rem, 12vw, 8rem) 1.5rem;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 1.1rem;
  }
  .eyebrow {
    margin: 0;
  }
  h1 {
    font-size: clamp(2.6rem, 8vw, 4.75rem);
    color: var(--text);
    max-width: 14ch;
  }
  .lede {
    margin: 0;
    max-width: 46ch;
    color: var(--text-muted);
    font-size: 1.05rem;
    line-height: 1.6;
  }
  .notice {
    margin: 0;
    max-width: 46ch;
    padding: 0.7rem 1rem;
    border-radius: var(--r-sm);
    background: var(--error-soft);
    color: var(--text);
    font-size: 0.9rem;
    line-height: 1.5;
  }
</style>
