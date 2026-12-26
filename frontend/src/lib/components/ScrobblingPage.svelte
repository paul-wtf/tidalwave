<script lang="ts">
  import { api, type NewScrobbleToken, type ScrobbleToken } from '#lib/api/client.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { formatLongDate, formatLongDateTime } from '#lib/format.ts';
  import PageHead from './PageHead.svelte';

  let tokens = $state<ScrobbleToken[]>([]);
  let status = $state<'loading' | 'ok' | 'error'>('loading');
  let label = $state('');
  let busy = $state(false);
  let error = $state<string | null>(null);
  let created = $state<NewScrobbleToken | null>(null);
  let copied = $state<string | null>(null);

  const tz = $derived($auth.user?.timezone ?? 'UTC');
  const origin = typeof location === 'undefined' ? '' : location.origin;
  const servers = [
    {
      client: 'Pano Scrobbler (Android)',
      url: `${origin}/listenbrainz/`,
      steps: 'Settings → Accounts → Custom ListenBrainz → set the API root above and paste a token.'
    },
    {
      client: 'TidaLuna (Tidal desktop)',
      url: `${origin}/listenbrainz`,
      steps: 'Plugin store → ListenBrainz → set the domain above and paste a token.'
    }
  ];

  async function load() {
    try {
      tokens = await api.scrobbleTokens();
      status = 'ok';
    } catch {
      status = 'error';
    }
  }

  $effect(() => {
    void load();
  });

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = text;
    } catch {
      copied = null;
    }
  }

  async function create(e: Event) {
    e.preventDefault();
    busy = true;
    error = null;
    try {
      const made = await api.createScrobbleToken(label.trim() || null);
      created = made;
      const { token: _secret, ...row } = made;
      tokens = [row, ...tokens];
      label = '';
    } catch {
      error = 'Could not create a token.';
    } finally {
      busy = false;
    }
  }

  async function revoke(token: ScrobbleToken) {
    busy = true;
    error = null;
    try {
      await api.deleteScrobbleToken(token.id);
      tokens = tokens.filter((t) => t.id !== token.id);
      if (created?.id === token.id) created = null;
    } catch {
      error = 'Could not revoke the token.';
    } finally {
      busy = false;
    }
  }
</script>

<PageHead eyebrow="your data" title="Scrobbling">
  <p>
    Scrobblers send your plays straight to tidalwave. Pick one below and point it at the server
    address with your token.
  </p>
</PageHead>
<div class="dashboard">
  <section class="glass">
    <ul class="servers">
      {#each servers as server (server.client)}
        <li>
          <span class="client">{server.client}</span>
          <div class="url">
            <code>{server.url}</code>
            <button type="button" class="ghost" onclick={() => copy(server.url)}>
              {copied === server.url ? 'Copied' : 'Copy'}
            </button>
          </div>
          <span class="steps">{server.steps}</span>
        </li>
      {/each}
    </ul>
  </section>

  <section class="glass" aria-labelledby="tokens-heading">
    <h2 id="tokens-heading">Tokens</h2>
    <p class="hint">One token per device, so you can revoke a lost phone without touching the PC.</p>
    <form class="create" onsubmit={create}>
      <label>
        <span>Label</span>
        <input bind:value={label} maxlength="40" placeholder="PC, Phone…" autocomplete="off" />
      </label>
      <button type="submit" class="primary" disabled={busy}>Create token</button>
    </form>
    {#if created}
      <div class="secret" role="status">
        <div class="url">
          <code>{created.token}</code>
          <button type="button" class="ghost" onclick={() => copy(created!.token)}>
            {copied === created.token ? 'Copied' : 'Copy'}
          </button>
        </div>
        <p>This token is shown once. Store it in your scrobbler now.</p>
      </div>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if status === 'error'}
      <p class="error">Could not load your tokens. Please try again.</p>
    {:else if status === 'ok' && tokens.length === 0}
      <p class="empty">No tokens yet.</p>
    {:else if tokens.length > 0}
      <ul class="tokens" aria-label="Tokens">
        {#each tokens as token (token.id)}
          <li>
            <span class="name">{token.label ?? 'Unnamed'}</span>
            <span class="facts">
              <span>Created {formatLongDate(token.created_at, tz)}</span>
              <span>
                {token.last_used_at
                  ? `Last used ${formatLongDateTime(token.last_used_at, tz)}`
                  : 'Never used'}
              </span>
            </span>
            <button
              type="button"
              class="ghost"
              aria-label={`Revoke ${token.label ?? 'Unnamed'}`}
              onclick={() => revoke(token)}
              disabled={busy}
            >Revoke</button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</div>

<style>
  section {
    padding: 1.4rem 1.5rem;
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
  }
  h2 {
    font-size: 1.35rem;
    margin: 0;
  }
  .hint,
  .secret p {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.88rem;
    line-height: 1.55;
    max-width: 48rem;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  li {
    padding: 0.7rem 0.85rem;
    border-radius: var(--r-sm);
    background: var(--mantle);
  }
  .servers li {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .client,
  .name {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .steps {
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .url {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
    min-width: 0;
  }
  code {
    font-family: var(--font-mono);
    font-size: 0.8rem;
    overflow-wrap: anywhere;
    min-width: 0;
  }
  .create {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0.6rem 0.8rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    font-size: 0.78rem;
    color: var(--text-muted);
  }
  .secret {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    padding: 0.7rem 0.85rem;
    border-radius: var(--r-sm);
    background: var(--accent-soft);
  }
  .tokens li {
    display: flex;
    align-items: center;
    gap: 0.4rem 1rem;
    flex-wrap: wrap;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 1.1rem;
    font-family: var(--font-mono);
    font-size: 0.72rem;
    color: var(--text-dim);
  }
  .tokens button {
    margin-left: auto;
  }
  input {
    background: var(--surface0);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.4rem 0.6rem;
    font-size: 0.85rem;
    width: 14rem;
    max-width: 100%;
  }
  button {
    background: var(--surface0);
    color: var(--text);
    border: 0;
    border-radius: var(--r-sm);
    padding: 0.4rem 0.85rem;
    font-size: 0.82rem;
    cursor: pointer;
    transition: background var(--dur-fast) var(--ease-out);
  }
  button:hover:not(:disabled) {
    background: var(--surface1);
  }
  input:focus-visible,
  button:focus-visible {
    outline: none;
    box-shadow: 0 0 0 2px var(--accent-text);
  }
  button:disabled {
    opacity: 0.55;
    cursor: default;
  }
  .primary,
  .primary:hover:not(:disabled) {
    background: var(--accent);
    color: var(--accent-contrast);
  }
  .ghost {
    color: var(--text-muted);
  }
  .empty {
    margin: 0;
    color: var(--text-dim);
    font-size: 0.88rem;
  }
  .error {
    margin: 0;
    color: var(--error);
    font-size: 0.85rem;
  }
</style>
