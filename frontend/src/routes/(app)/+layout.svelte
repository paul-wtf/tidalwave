<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { auth, loadMe } from '#lib/stores/auth.ts';
  import { afterLogin } from '#lib/afterLogin.ts';
  import Header from '#lib/components/Header.svelte';
  import Nav from '#lib/components/Nav.svelte';
  import Search from '#lib/components/Search.svelte';
  import RangeSelector from '#lib/components/RangeSelector.svelte';
  import ShareManager from '#lib/components/ShareManager.svelte';
  import AccountPanel from '#lib/components/AccountPanel.svelte';
  import ConnectTidalBanner from '#lib/components/ConnectTidalBanner.svelte';
  import Landing from '#lib/components/Landing.svelte';
  import type { Snippet } from 'svelte';

  let { children }: { children?: Snippet } = $props();

  onMount(loadMe);

  const invited = $derived(page.url.pathname.startsWith('/compare/invite/'));

  $effect(() => {
    if ($auth.loading) return;
    const next = afterLogin(page.url.pathname, $auth.user != null, () => sessionStorage);
    if (next) void goto(next);
  });
</script>

<Header foldTheme={$auth.user != null}>
  {#snippet nav()}
    {#if $auth.user}<Nav admin={$auth.user.is_admin} />{/if}
  {/snippet}
  {#if $auth.user}
    <Search />
    <RangeSelector />
    <ShareManager />
    <AccountPanel />
  {/if}
</Header>

{#if $auth.loading}
  <p class="centered">Loading…</p>
{:else if $auth.user}
  <ConnectTidalBanner />
  {@render children?.()}
{:else}
  {#if invited}
    <p class="invited">
      Someone invited you to compare your listening. Sign in with Tidal, and the invite opens right
      after.
    </p>
  {/if}
  <Landing />
{/if}

<style>
  .invited {
    max-width: 40rem;
    margin: calc(var(--viewport-r) + 16px) auto 0;
    padding: 0.8rem 1.1rem;
    border-radius: var(--r-sm);
    background: var(--accent-soft);
    text-align: center;
  }
  .centered {
    text-align: center;
    padding: 4rem 1.5rem;
    color: var(--text-muted);
  }
</style>
