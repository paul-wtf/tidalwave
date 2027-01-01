<script lang="ts">
  import { statsApi, type NowPlaying } from '#lib/api/client.ts';
  import { artistHref, trackHref } from '#lib/links.ts';
  import Cover from './Cover.svelte';

  let { token }: { token?: string } = $props();

  const POLL_MS = 30_000;

  let track = $state<NowPlaying | null>(null);
  let live = $state(false);
  const base = $derived(token ? `/s/${token}` : '');

  $effect(() => {
    const client = statsApi(token);
    let timer: ReturnType<typeof setInterval> | undefined;
    let current = true;
    track = null;
    live = false;

    async function ask() {
      try {
        const answer = await client.nowPlaying();
        if (!current) return;
        track = answer;
        live = answer !== null;
      } catch {
        if (current) live = false;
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
      current = false;
      stop();
      document.removeEventListener('visibilitychange', onVisibility);
    };
  });
</script>

{#if track}
  <section class="now" aria-label="Now playing">
    <Cover src={track.image_url} alt="" size={34} />
    <span class="eq" class:live data-testid="equalizer" aria-hidden="true"><i></i><i></i><i></i></span>
    <span class="line" data-testid="line">
      now playing
      <a href={trackHref(base, track.artist, track.track)}>{track.track}</a>
      ·
      <a href={artistHref(base, track.artist)}>{track.artist}</a>
    </span>
  </section>
{/if}

<style>
  .now {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    max-width: 100%;
    color: var(--text-muted);
    font-size: 12.5px;
  }
  /* each name shrinks on its own, so a long track cannot push the artist out of sight */
  .line {
    display: flex;
    gap: 1ch;
    min-width: 0;
    white-space: nowrap;
  }
  a {
    min-width: 3ch;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }
  a:hover {
    color: var(--accent-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .eq {
    display: flex;
    flex: none;
    align-items: flex-end;
    gap: 2px;
    height: 12px;
  }
  .eq i {
    width: 3px;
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
