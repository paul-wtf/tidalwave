<script lang="ts">
  import { flushSync, onDestroy, type Snippet } from 'svelte';
  import { writable } from 'svelte/store';
  import { onNavigate } from '$app/navigation';
  import { page } from '$app/state';
  import AccountPanel from './AccountPanel.svelte';
  import PhoneBar from './PhoneBar.svelte';
  import Rail from './Rail.svelte';
  import RangePopover from './RangePopover.svelte';
  import ShareManager from './ShareManager.svelte';
  import TimeStrip from './TimeStrip.svelte';
  import { localDate, type Span } from '#lib/days.ts';
  import { OPEN, nextFold } from '#lib/fold.ts';
  import { isSearchKey } from '#lib/searchKey.ts';
  import { CHAPTERS, currentSection, type RailLink } from '#lib/sections.ts';
  import { sidePanel } from '#lib/sidePanel.ts';
  import { narrowed, ownPreset, ownStrip, sharedPreset, sharedStrip } from '#lib/stripModel.ts';
  import { auth } from '#lib/stores/auth.ts';
  import { clearHistory, history } from '#lib/stores/history.ts';
  import { followDay, now, refreshDay, refreshNow } from '#lib/stores/now.ts';
  import { range, selFromSpan, type PresetKey } from '#lib/stores/range.ts';
  import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
  import { phone, selectedSpan } from '#lib/stores/shell.ts';
  import { loadViewHistory } from '#lib/stores/viewHistory.ts';

  let { links, data = [], user = null, token, children }: {
    links: RailLink[];
    data?: RailLink[];
    user?: { username: string } | null;
    token?: string;
    children?: Snippet;
  } = $props();

  const own = $derived(token == null);
  const username = $derived(user?.username);
  const scope = $derived($sharedScope?.span ?? null);
  const ownTz = $derived(own ? $auth.user?.timezone ?? 'UTC' : null);
  const tz = $derived(ownTz ?? $sharedScope?.tz ?? 'UTC');
  const today = $derived(localDate($now, tz));
  const strip = $derived(
    own ? ownStrip($range, tz, $now, $history) : sharedStrip($sharedRange, scope, today, $history)
  );

  $effect.pre(() => {
    void token;
    clearHistory();
  });

  $effect(() => {
    void [username, ownTz, $now];
    void loadViewHistory(token);
  });

  $effect(() => followDay(tz));

  $effect(() => selectedSpan.set(strip.span && { span: strip.span, today }));
  onDestroy(() => selectedSpan.set(null));

  function commit(span: Span) {
    refreshDay();
    if (own) range.set(selFromSpan(span, today));
    else sharedRange.set(narrowed(span, scope));
  }

  function choose(key: PresetKey) {
    refreshDay();
    if (own) range.set(ownPreset(key, $range, tz, $now, $history));
    else sharedRange.set(sharedPreset(key, $sharedRange, scope));
  }

  const sheetOpen = writable(false);
  let searching = $state(false);
  let sheet: HTMLElement | undefined = $state();
  let searchButton: HTMLButtonElement | undefined = $state();
  let sectionButton: HTMLButtonElement | undefined = $state();
  const section = $derived(currentSection([...links, ...data], page.url.pathname)?.label ?? 'Sections');
  const sub = $derived(
    page.url.pathname === (own ? '/insights' : `/s/${token}/insights`) ? CHAPTERS : []
  );

  let fold = $state.raw(OPEN);
  const folded = $derived($phone && fold.folded);

  $effect(() => {
    if ($phone) return;
    sheetOpen.set(false);
    fold = OPEN;
  });

  // The sheet and the panels return the focus to what has it when they open, and Safari
  // does not focus a button that is tapped.
  function toggleSections() {
    sectionButton?.focus();
    searching = false;
    sheetOpen.update((open) => !open);
  }

  function toggleSearch() {
    searchButton?.focus();
    searching = !($sheetOpen && searching);
    sheetOpen.set(searching);
    // iOS only shows the keyboard when the field gets the focus within the tap itself.
    flushSync();
    if (searching) sheet?.querySelector('input')?.focus();
  }

  function leaveSheet() {
    sheetOpen.set(false);
    sectionButton?.focus();
  }

  function onkeydown(e: KeyboardEvent) {
    if (!$phone || $sheetOpen || !isSearchKey(e)) return;
    e.preventDefault();
    toggleSearch();
  }

  function onscroll() {
    if (!$phone) return;
    fold = nextFold(fold, window.scrollY, document.documentElement.scrollHeight, window.innerHeight);
  }

  onNavigate(() => {
    refreshNow();
    sheetOpen.set(false);
  });

  function onvisibilitychange() {
    if (document.visibilityState === 'visible') refreshNow();
  }
</script>

<svelte:window {onkeydown} {onscroll} />
<svelte:document {onvisibilitychange} />

<div class="shell" class:folded>
  {#if $phone}
    <PhoneBar
      label={section}
      open={$sheetOpen}
      {searching}
      onsearch={toggleSearch}
      onsections={toggleSections}
      bind:searchButton
      bind:sectionButton
    />
    {#if $sheetOpen}
      <div
        class="navigation-sheet"
        role="dialog"
        aria-label="Navigation"
        tabindex="-1"
        bind:this={sheet}
        {@attach sidePanel(sheetOpen, 'navigation')}
      >
        <Rail {links} {data} {sub} {user} {token} sheet onnavigate={leaveSheet} />
      </div>
    {/if}
  {:else}
    <div class="side"><Rail {links} {data} {sub} {user} {token} /></div>
  {/if}

  <main inert={$sheetOpen}>{@render children?.()}</main>

  <div class="bottom">
    <TimeStrip
      history={$history}
      {today}
      {...strip}
      oncommit={commit}
      onpreset={choose}
      {folded}
      onunfold={() => (fold = { ...OPEN, turn: window.scrollY })}
    >
      {#snippet popover(close)}
        <RangePopover mode={own ? 'own' : 'shared'} bounds={own ? undefined : scope ?? undefined} onclose={close} />
      {/snippet}
    </TimeStrip>
  </div>

  {#if own}
    <ShareManager />
    <AccountPanel />
  {/if}
</div>

<style>
  /* The frame is drawn in routes/+layout.svelte. :has() ties its edges to the shell being
     rendered; a plain :root rule would stay loaded on pages without one. */
  :global(:root:has(.shell)) {
    --viewport-left: var(--rail-w);
    --viewport-bottom: var(--strip-h);
    scroll-padding: var(--viewport-top) 0 var(--viewport-bottom);
  }
  :global(:root:has(.navigation-sheet)) {
    overflow: hidden;
  }

  main {
    min-height: 100vh;
    /* The height of the open strip also while it is folded: a shorter page would move the
       scroll position at its end, and that would unfold the strip again. */
    padding: var(--viewport-top) var(--viewport-right) var(--strip-h) var(--viewport-left);
    background: var(--ground);
  }
  .side,
  .bottom {
    position: fixed;
    bottom: 0;
    left: 0;
    z-index: 61;
    background: var(--mantle);
  }
  .side {
    top: 0;
    width: var(--rail-w);
  }
  .bottom {
    right: 0;
    left: var(--rail-w);
    height: var(--viewport-bottom);
  }

  @media (max-width: 899px) {
    :global(:root:has(.shell)) {
      --viewport-top: var(--bar-h);
      --viewport-right: 6px;
      --viewport-left: 6px;
    }
    :global(:root:has(.shell.folded)) {
      --viewport-bottom: 44px;
    }
    .bottom {
      left: 0;
      transition: height var(--dur-fast) var(--ease-out);
    }
    .navigation-sheet {
      position: fixed;
      inset: var(--viewport-top) var(--viewport-right) var(--viewport-bottom) var(--viewport-left);
      z-index: 70;
      overflow-y: auto;
      overscroll-behavior: contain;
      border-radius: var(--viewport-r);
      background: var(--ground);
      outline: none;
    }
  }
</style>
