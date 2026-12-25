<script lang="ts">
  import { page } from '$app/state';
  import type { Writable } from 'svelte/store';
  import Search from './Search.svelte';
  import ThemeToggle from './ThemeToggle.svelte';
  import { currentSection, type RailLink } from '#lib/sections.ts';
  import { logout } from '#lib/stores/auth.ts';
  import { accountOpen, shareOpen } from '#lib/stores/shell.ts';

  let { links, data = [], sub = [], user = null, token, sheet = false, onnavigate }: {
    links: RailLink[];
    data?: RailLink[];
    sub?: { href: string; label: string }[];
    user?: { username: string } | null;
    token?: string;
    sheet?: boolean;
    onnavigate?: () => void;
  } = $props();

  const own = $derived(token == null);
  const here = $derived(currentSection([...links, ...data], page.url.pathname));
  let logoutFailed = $state(false);

  function toggle(open: Writable<boolean>, e: MouseEvent & { currentTarget: HTMLButtonElement }) {
    // Safari does not focus a clicked button, and the panel returns the focus to where it was.
    e.currentTarget.focus();
    open.update((o) => !o);
    onnavigate?.();
  }

  async function leave() {
    logoutFailed = false;
    try {
      await logout();
    } catch {
      logoutFailed = true;
    }
  }
</script>

{#snippet entry(link: RailLink)}
  <a
    class="entry"
    href={link.href}
    aria-current={link.href === here?.href ? 'page' : undefined}
    onclick={() => onnavigate?.()}
  >
    <i aria-hidden="true"></i>{link.label}
  </a>
{/snippet}

<div class="rail" class:sheet>
  {#if !sheet}
    <a class="brand" href="/" onclick={() => onnavigate?.()}>
      <span class="mark" aria-hidden="true"></span>
      tidalwave
    </a>
  {/if}
  <Search {token} placement={sheet ? 'sheet' : 'rail'} {onnavigate} />
  <div class="middle">
    <nav aria-label="Sections">
      {#each links as link (link.href)}
        {@render entry(link)}
        {#if sub.length > 0 && link.href === here?.href}
          <div class="sub">
            {#each sub as s (s.href)}
              <a href={s.href} onclick={() => onnavigate?.()}>{s.label}</a>
            {/each}
          </div>
        {/if}
      {/each}
    </nav>
    {#if own}
      <nav class="data" aria-label="Your data">
        <p class="eyebrow">your data</p>
        <div class="entries">
          {#each data as link (link.href)}
            {@render entry(link)}
          {/each}
          <button
            type="button"
            class="entry"
            data-opens="share"
            aria-haspopup="dialog"
            aria-expanded={$shareOpen}
            onclick={(e) => toggle(shareOpen, e)}
          >
            <i aria-hidden="true"></i>Share links
          </button>
        </div>
      </nav>
    {/if}
  </div>
  {#if logoutFailed}<p class="error" role="alert">Could not log out.</p>{/if}
  <div class="foot">
    {#if own && user}
      <button
        type="button"
        class="account"
        title={user.username}
        data-opens="account"
        aria-haspopup="dialog"
        aria-expanded={$accountOpen}
        onclick={(e) => toggle(accountOpen, e)}
      >
        {user.username}
      </button>
      {#if sheet}
        <button type="button" class="logout" onclick={leave}>Log out</button>
      {/if}
    {/if}
    <span class="theme"><ThemeToggle small /></span>
  </div>
</div>

<style>
  .rail {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    padding: 14px 14px 16px 20px;
  }
  .brand {
    display: inline-flex;
    align-self: flex-start;
    align-items: center;
    gap: 9px;
    margin: 4px 0 18px;
    color: var(--text);
    font-family: var(--font-display);
    font-size: 21px;
    font-weight: 700;
    letter-spacing: -0.02em;
    text-decoration: none;
  }
  .mark {
    width: 11px;
    height: 11px;
    border-radius: 2px;
    background: var(--accent);
  }
  .middle {
    flex: 1;
    min-height: 0;
    margin-top: 18px;
    overflow-y: auto;
    scrollbar-width: none;
  }
  nav,
  .entries {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .entry {
    display: flex;
    flex: none;
    align-items: center;
    gap: 10px;
    padding: 7px 10px;
    border: 0;
    border-radius: var(--r-xs);
    background: none;
    color: var(--text-muted);
    font: inherit;
    font-size: 13.5px;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
  .entry:hover {
    color: var(--text);
  }
  /* Inset, because the scrolling middle would cut an outer ring off. */
  .entry:focus-visible,
  .sub a:focus-visible {
    outline-offset: -2px;
  }
  .entry i {
    width: 5px;
    height: 5px;
    background: var(--surface1);
  }
  .entry[aria-current='page'] {
    background: var(--surface0);
    color: var(--text);
  }
  .entry[aria-current='page'] i {
    background: var(--accent);
  }
  .sub {
    display: flex;
    flex-direction: column;
    gap: 1px;
    margin: 2px 0 4px 25px;
  }
  .sub a {
    padding: 4px 10px;
    border-radius: var(--r-xs);
    color: var(--text-dim);
    font-size: 12.5px;
    text-decoration: none;
  }
  .sub a:hover {
    color: var(--text);
  }
  .eyebrow {
    margin: 20px 0 6px 10px;
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 4px 0 10px;
    font-size: 13px;
  }
  .foot button.account,
  .foot button.logout {
    padding: 4px 0;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    cursor: pointer;
  }
  .account {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .foot button.logout {
    flex: none;
    color: var(--text-dim);
  }
  .theme {
    display: flex;
    margin-left: auto;
  }
  .error {
    margin: 8px 0 0 10px;
    color: var(--error);
    font-size: 12px;
  }

  /* An admin's rail still fits a window 600px high without scrolling. */
  @media (max-height: 699px) {
    .rail:not(.sheet) .brand {
      margin-bottom: 10px;
    }
    .rail:not(.sheet) .middle {
      margin-top: 10px;
    }
    .rail:not(.sheet) .entry {
      padding-block: 3px;
    }
    .rail:not(.sheet) .eyebrow {
      margin-top: 10px;
    }
  }

  .sheet {
    height: auto;
    padding: 16px 14px;
  }
  .sheet .middle {
    flex: none;
    overflow: visible;
  }
  .sheet .entry {
    gap: 12px;
    padding: 7px 12px;
    border-radius: var(--r-sm);
    font-size: 14.5px;
  }
  .sheet .eyebrow {
    margin: 18px 0 6px 12px;
  }
  .sheet .entries {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }
  .sheet .foot {
    gap: 14px;
    margin-top: 14px;
    padding: 8px 12px 0;
    font-size: 14px;
  }
</style>
