<script lang="ts">
  import { onMount } from 'svelte';
  import { statsApi, type NowPlaying } from '#lib/api/client.ts';
  import { artistHref, trackHref } from '#lib/links.ts';
  import Cover from './Cover.svelte';

  let { token, compact = false }: { token?: string; compact?: boolean } = $props();

  const POLL_MS = 30_000;

  let track = $state<NowPlaying | null>(null);
  let live = $state(false);
  const base = $derived(token ? `/s/${token}` : '');

  onMount(() => {
    let timer: ReturnType<typeof setInterval> | undefined;
    let mounted = true;

    async function ask() {
      try {
        const answer = await statsApi(token).nowPlaying();
        if (!mounted) return;
        track = answer;
        live = answer !== null;
      } catch {
        if (mounted) live = false;
      }
    }
    function stop() {
      clearInterval(timer);
      timer = undefined;
    }
    function start() {
      stop();
      void ask();
      timer = setInterval(ask, POLL_MS);
    }
    function onVisibility() {
      if (document.visibilityState === 'visible') start();
      else stop();
    }

    document.addEventListener('visibilitychange', onVisibility);
    if (document.visibilityState === 'visible') start();
    return () => {
      mounted = false;
      stop();
      document.removeEventListener('visibilitychange', onVisibility);
    };
  });
</script>

{#snippet equalizer()}
  <span class="eq" class:live data-testid="equalizer" aria-hidden="true"><i></i><i></i><i></i></span>
{/snippet}

{#if track}
  {@const title = trackHref(base, track.artist, track.track)}
  {@const artist = artistHref(base, track.artist)}
  <section class="now" class:glass={!compact} class:compact aria-label="Now playing">
    <Cover src={track.image_url} alt="" size={compact ? 34 : 48} />
    {#if compact}
      {@render equalizer()}
      <span class="line" data-testid="line">
        now playing
        <a class="title" href={title}>{track.track}</a>
        ·
        <a class="artist" href={artist}>{track.artist}</a>
      </span>
    {:else}
      <div class="text">
        <span class="eyebrow">now playing</span>
        <a class="title" href={title}>{track.track}</a>
        <a class="artist" href={artist}>{track.artist}</a>
      </div>
      {@render equalizer()}
    {/if}
  </section>
{/if}

<style>
  .now {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    padding: 0.8rem 1.4rem 0.8rem 0.8rem;
  }
  .text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    line-height: 1.35;
  }
  a {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-decoration: none;
  }
  a:hover {
    color: var(--accent-text);
  }
  .title {
    color: var(--text);
    font-weight: 700;
  }
  .artist {
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .eq {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 20px;
  }
  .eq i {
    width: 4px;
    height: 100%;
    border-radius: 2px;
    background: var(--accent);
    transform-origin: bottom;
  }
  .eq i:nth-child(1) {
    transform: scaleY(0.45);
  }
  .eq i:nth-child(2) {
    transform: scaleY(0.9);
  }
  .eq i:nth-child(3) {
    transform: scaleY(0.65);
  }
  .eq.live i {
    animation: bounce 900ms var(--ease-out) infinite alternate;
  }
  .eq.live i:nth-child(2) {
    animation-duration: 700ms;
    animation-delay: -300ms;
  }
  .eq.live i:nth-child(3) {
    animation-duration: 1100ms;
    animation-delay: -500ms;
  }
  .compact {
    display: inline-flex;
    gap: 9px;
    max-width: 100%;
    padding: 0;
    color: var(--text-muted);
    font-size: 12.5px;
  }
  /* each name shrinks on its own, so a long track cannot push the artist out of sight */
  .compact .line {
    display: flex;
    gap: 1ch;
    min-width: 0;
    white-space: nowrap;
  }
  .compact .title,
  .compact .artist {
    min-width: 3ch;
    color: var(--text);
    font-size: inherit;
    font-weight: 600;
  }
  .compact a:hover {
    color: var(--accent-text);
  }
  .compact .eq {
    flex: none;
    gap: 2px;
    height: 12px;
  }
  .compact .eq i {
    width: 3px;
  }
  @keyframes bounce {
    from {
      transform: scaleY(0.25);
    }
    to {
      transform: scaleY(1);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .eq.live i {
      animation: none;
    }
  }
</style>
