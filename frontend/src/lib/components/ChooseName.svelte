<script lang="ts">
  import { api, ApiError } from '#lib/api/client.ts';
  import { loadMe } from '#lib/stores/auth.ts';

  let { suggestedName, tidalUserId }: { suggestedName: string; tidalUserId?: string } = $props();

  let name = $derived(suggestedName);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let expired = $state(false);

  async function submit(e: Event) {
    e.preventDefault();
    busy = true;
    error = null;
    try {
      await api.register(name.trim());
      await loadMe();
    } catch (err) {
      const code = err instanceof ApiError ? err.status : 0;
      expired = code === 404;
      error =
        code === 409 ? 'That name is taken.'
        : code === 422 ? 'Use 2 to 30 letters, digits, dots, dashes or underscores.'
        : code === 404 ? 'That sign-in has expired.'
        : 'Could not create your profile. Please try again.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="choose">
  <h2>Choose your name</h2>
  <p class="existing">
    Already used tidalwave before signing in with Tidal? Open it in the browser you used then and
    connect your Tidal account from there, or ask the admin{tidalUserId
      ? ` to connect your profile to Tidal user ${tidalUserId}`
      : ''}.
  </p>
  <form onsubmit={submit}>
    <label>
      <span>Name</span>
      <input type="text" bind:value={name} autocomplete="off" spellcheck="false" maxlength="30" />
    </label>
    <p class="help">
      2 to 30 letters, digits, dots, dashes or underscores. It shows on pages you share.
    </p>
    {#if error}
      <p class="error" role="alert">
        {error}
        {#if expired}<a href={api.loginUrl()}>Sign in with Tidal again</a>{/if}
      </p>
    {/if}
    <button type="submit" disabled={busy || !name.trim()}>Continue</button>
  </form>
</div>

<style>
  .choose {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.9rem;
    max-width: 30rem;
  }
  h2 {
    font-size: 1.5rem;
    color: var(--text);
  }
  p {
    margin: 0;
  }
  .existing {
    color: var(--text-muted);
    font-size: 0.9rem;
    line-height: 1.55;
  }
  form {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.6rem;
    width: min(100%, 20rem);
    text-align: left;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font-size: 0.78rem;
    color: var(--text-muted);
  }
  input {
    background: var(--surface0);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.55rem 0.7rem;
    font-size: 0.95rem;
  }
  input:focus-visible {
    outline: none;
    box-shadow: 0 0 0 2px var(--accent-text);
  }
  .help {
    font-size: 0.75rem;
    color: var(--text-dim);
  }
  .error {
    color: var(--error);
    font-size: 0.85rem;
  }
  button {
    background: var(--accent-text);
    color: var(--accent-contrast);
    font-weight: 700;
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.7rem 1.6rem;
    font-size: 1rem;
    cursor: pointer;
    transition: background var(--dur-fast) var(--ease-out);
  }
  @media (hover: hover) {
    button:hover:not(:disabled) {
      background: var(--accent);
    }
  }
  button:focus-visible {
    outline-offset: 3px;
  }
  button:disabled {
    opacity: 0.55;
    cursor: default;
  }
</style>
