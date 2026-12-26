<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { auth, loadMe } from '#lib/stores/auth.ts';
  import { afterLogin } from '#lib/afterLogin.ts';
  import { DATA_LINKS, ownSections } from '#lib/sections.ts';
  import Brand from '#lib/components/Brand.svelte';
  import ConnectTidalBanner from '#lib/components/ConnectTidalBanner.svelte';
  import Landing from '#lib/components/Landing.svelte';
  import Shell from '#lib/components/Shell.svelte';
  import ThemeToggle from '#lib/components/ThemeToggle.svelte';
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

{#if $auth.user}
  <Shell links={ownSections($auth.user.is_admin)} data={DATA_LINKS} user={$auth.user}>
    <ConnectTidalBanner />
    {@render children?.()}
  </Shell>
{:else}
  <div class="signed-out">
    <header>
      <Brand />
      <ThemeToggle />
    </header>
    {#if $auth.loading}
      <p class="centered">Loading…</p>
    {:else if $auth.failed}
      <div class="centered">
        <p>Could not reach tidalwave.</p>
        <button type="button" class="chip" onclick={loadMe}>Try again</button>
      </div>
    {:else}
      {#if invited}
        <p class="invited">
          Someone invited you to compare your listening. Sign in with Tidal, and the invite opens
          right after.
        </p>
      {/if}
      <Landing />
    {/if}
  </div>
{/if}

<style>
  .signed-out {
    padding: var(--viewport-top) var(--viewport-right) var(--viewport-bottom) var(--viewport-left);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 14px clamp(1rem, 4vw, 2rem);
  }
  .invited {
    max-width: 40rem;
    margin: 1rem auto 0;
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
