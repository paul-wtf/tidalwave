<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type PendingRegistration } from '#lib/api/client.ts';
  import ConnectButton from './ConnectButton.svelte';
  import ChooseName from './ChooseName.svelte';
  import { takeLoginError } from '#lib/loginError.ts';

  let notice = $state<string | null>(null);
  let pending = $state<PendingRegistration | null>(null);

  onMount(() => {
    notice = takeLoginError();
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
    <ChooseName suggestedName={pending.suggested_name} tidalUserId={pending.tidal_user_id} />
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
