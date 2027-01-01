<script lang="ts">
  import { onDestroy } from 'svelte';
  import { api, ApiError } from '#lib/api/client.ts';
  import { auth, logout } from '#lib/stores/auth.ts';
  import { accountOpen } from '#lib/stores/shell.ts';
  import { sidePanel } from '#lib/sidePanel.ts';

  let busy = $state(false);
  let error = $state<string | null>(null);
  let deleting = $state(false);
  let typed = $state('');
  let webhook = $state('');
  let report = $state<{ text: string; failed: boolean } | null>(null);
  let nameError = $state<string | null>(null);

  const user = $derived($auth.user);
  let name = $derived(user?.username ?? '');
  const zones = $derived.by(() => {
    const all = new Set<string>(
      typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
    );
    all.add('UTC');
    if (user?.timezone) all.add(user.timezone);
    return [...all].sort();
  });

  onDestroy(() => accountOpen.set(false));

  async function changeTimezone(e: Event) {
    const select = e.currentTarget as HTMLSelectElement;
    busy = true;
    error = null;
    try {
      const updated = await api.updateMe({ timezone: select.value });
      auth.update((s) => ({ ...s, user: updated }));
    } catch {
      select.value = user?.timezone ?? 'UTC';
      error = 'Could not change the timezone.';
    } finally {
      busy = false;
    }
  }

  async function rename(e: Event) {
    e.preventDefault();
    busy = true;
    nameError = null;
    try {
      const updated = await api.renameMe(name.trim());
      auth.update((s) => ({ ...s, user: updated }));
    } catch (err) {
      const code = err instanceof ApiError ? err.status : 0;
      nameError =
        code === 409 ? 'That name is taken.'
        : code === 422 ? 'Use 2 to 30 letters, digits, dots, dashes or underscores.'
        : 'Could not change the name.';
    } finally {
      busy = false;
    }
  }

  async function saveWebhook(e: Event) {
    e.preventDefault();
    busy = true;
    report = null;
    try {
      const updated = await api.setWebhook(webhook.trim());
      auth.update((s) => ({ ...s, user: updated }));
      webhook = '';
    } catch (err) {
      report = {
        failed: true,
        text: err instanceof ApiError && err.status === 422
          ? 'That is not a Discord webhook URL. It starts with https://discord.com/api/webhooks/.'
          : 'Could not save the webhook.'
      };
    } finally {
      busy = false;
    }
  }

  async function sendTest() {
    busy = true;
    report = null;
    try {
      await api.testWebhook();
      report = { failed: false, text: 'Test message sent.' };
    } catch {
      report = { failed: true, text: 'Discord did not take the test message.' };
    } finally {
      busy = false;
    }
  }

  async function removeWebhook() {
    busy = true;
    report = null;
    try {
      const updated = await api.clearWebhook();
      auth.update((s) => ({ ...s, user: updated }));
    } catch {
      report = { failed: true, text: 'Could not remove the webhook.' };
    } finally {
      busy = false;
    }
  }

  function closeDeletion() {
    deleting = false;
    typed = '';
  }

  $effect(() => {
    if (!$accountOpen) closeDeletion();
  });

  async function deleteAccount(e: Event) {
    e.preventDefault();
    if (typed !== user?.username) return;
    busy = true;
    error = null;
    try {
      await api.deleteAccount();
      auth.set({ user: null, loading: false });
    } catch {
      error = 'Could not delete the account.';
    } finally {
      busy = false;
    }
  }

  async function leave() {
    error = null;
    try {
      await logout();
    } catch {
      error = 'Could not log out.';
    }
  }
</script>

{#if user && $accountOpen}
  <div
    class="panel side-panel"
    role="dialog"
    aria-label="Account"
    tabindex="-1"
    {@attach sidePanel(accountOpen, 'account')}
  >
    <p class="tidal">
      {user.tidal_user_id ? `Tidal user ${user.tidal_user_id}` : 'Not connected to Tidal yet'}
    </p>
    <form class="name" onsubmit={rename}>
      <label>
        <span>Name</span>
        <input
          type="text"
          bind:value={name}
          autocomplete="off"
          spellcheck="false"
          maxlength="30"
        />
      </label>
      <button type="submit" disabled={busy || !name.trim() || name.trim() === user.username}>
        Rename
      </button>
    </form>
    {#if nameError}<p class="error" role="alert">{nameError}</p>{/if}
    <label>
      <span>Timezone</span>
      <select value={user.timezone ?? 'UTC'} onchange={changeTimezone} disabled={busy}>
        {#each zones as zone (zone)}
          <option value={zone}>{zone}</option>
        {/each}
      </select>
    </label>
    <div class="export">
      <span>Export my data</span>
      <a href={api.exportUrl('csv')} download>CSV</a>
      <a href={api.exportUrl('json')} download>JSON</a>
      <a href={api.exportUrl('csv', 'merges')} download>Merges CSV</a>
    </div>
    <div class="report">
      <span class="heading">Weekly report on Discord</span>
      {#if user.weekly_report_webhook}
        <span class="hook">{user.weekly_report_webhook}</span>
        <div class="row">
          <button type="button" onclick={sendTest} disabled={busy}>Send test</button>
          <button type="button" class="ghost" onclick={removeWebhook} disabled={busy}>Remove</button>
        </div>
      {:else}
        <form onsubmit={saveWebhook}>
          <label>
            <span>Discord webhook URL</span>
            <input
              type="url"
              bind:value={webhook}
              placeholder="https://discord.com/api/webhooks/…"
              autocomplete="off"
              spellcheck="false"
            />
          </label>
          <button type="submit" disabled={busy || !webhook.trim()}>Save</button>
        </form>
        <p class="hint">Every Monday morning, a summary of last week goes to this channel.</p>
      {/if}
      {#if report}
        <p class={report.failed ? 'error' : 'ok'} role={report.failed ? 'alert' : 'status'}>
          {report.text}
        </p>
      {/if}
    </div>
    <button type="button" class="ghost" onclick={leave}>Log out</button>
    {#if deleting}
      <form class="danger" onsubmit={deleteAccount}>
        <p>
          This deletes your tidalwave account with all your listens, your share links and your
          comparisons. It cannot be undone. Your Tidal account stays as it is.
        </p>
        <label>
          <span>Type {user.username} to confirm</span>
          <input type="text" bind:value={typed} autocomplete="off" spellcheck="false" />
        </label>
        <div class="row">
          <button type="button" onclick={closeDeletion}>Cancel</button>
          <button type="submit" class="destroy" disabled={busy || typed !== user.username}>
            Delete account for good
          </button>
        </div>
      </form>
    {:else}
      <button type="button" class="ghost" onclick={() => (deleting = true)}>
        Delete account
      </button>
    {/if}
    {#if error}
      <p class="error" role="alert">{error}</p>
    {/if}
  </div>
{/if}

<style>
  .panel {
    --panel-w: 19rem;
  }
  .tidal {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.75rem;
    overflow-wrap: anywhere;
  }
  .name {
    display: flex;
    align-items: flex-end;
    gap: 0.4rem;
  }
  .name label {
    flex: 1;
    min-width: 0;
  }
  .error {
    margin: 0;
    color: var(--error);
    font-size: 0.78rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font-size: 0.78rem;
    color: var(--text-muted);
  }
  select {
    background: var(--surface1);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.35rem 0.5rem;
    font-size: 0.82rem;
  }
  select:focus-visible,
  input:focus-visible {
    outline: none;
    box-shadow: 0 0 0 2px var(--accent-text);
  }
  input {
    background: var(--surface1);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.35rem 0.5rem;
    font-size: 0.82rem;
  }
  .report {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    font-size: 0.82rem;
  }
  .report form {
    display: flex;
    align-items: flex-end;
    gap: 0.4rem;
  }
  .report label {
    flex: 1;
    min-width: 0;
  }
  .hook {
    font-family: var(--font-mono);
    font-size: 0.72rem;
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  .hint {
    margin: 0;
    font-size: 0.75rem;
    color: var(--text-dim);
  }
  .ok {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.78rem;
  }
  .export {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.82rem;
  }
  .export span {
    flex: 1 0 100%;
  }
  .export a {
    white-space: nowrap;
    padding: 0.4rem 0.85rem;
    border-radius: var(--r-sm);
    background: var(--surface1);
    color: var(--text);
    text-decoration: none;
  }
  .export a:focus-visible {
    outline: none;
    box-shadow: 0 0 0 2px var(--accent-text);
  }
  .danger {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    padding: 0.7rem;
    border-radius: var(--r-sm);
    background: var(--error-soft);
  }
  .danger p {
    margin: 0;
    font-size: 0.78rem;
    line-height: 1.5;
  }
  .danger label {
    color: var(--text);
  }
  .row {
    display: flex;
    gap: 0.4rem;
  }
  .row .destroy {
    flex: 1;
  }
  .panel .destroy,
  .panel .destroy:hover {
    background: var(--error);
    color: var(--accent-contrast);
  }
  button:disabled {
    opacity: 0.55;
    cursor: default;
  }
  button {
    background: var(--surface0);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.4rem 0.85rem;
    font-size: 0.82rem;
    cursor: pointer;
    transition: box-shadow var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out);
  }
  button:focus-visible {
    box-shadow: 0 0 0 2px var(--accent-text);
  }
  .panel button {
    background: var(--surface1);
  }
  /* The panel is surface0 and its buttons already rest on surface1, so hover steps down. */
  .panel button:hover:not(:disabled, .destroy) {
    background: var(--base);
  }
  .ghost {
    color: var(--subtext1);
  }
</style>
