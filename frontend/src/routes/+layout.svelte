<script lang="ts">
  import '@fontsource-variable/jetbrains-mono';
  import '@fontsource-variable/jetbrains-mono/wght-italic.css';
  import '#lib/theme/tokens.css';
  import { onMount } from 'svelte';
  import { loadConfig } from '#lib/stores/config.ts';
  let { children } = $props();

  onMount(() => {
    void loadConfig();
  });
</script>

{@render children?.()}

<!-- Zen-Frame, as in Frame.qml / paul.wtf: a mantle border strip around the
     viewport with concave corners. Shell.svelte widens the edges it puts the
     rail, the phone bar and the time strip on. -->
<div class="zen-frame" aria-hidden="true"><i></i><i></i><i></i><i></i></div>

<style>
  .zen-frame {
    position: fixed;
    inset: 0;
    border: solid var(--mantle);
    border-width: var(--viewport-top) var(--viewport-right) var(--viewport-bottom) var(--viewport-left);
    pointer-events: none;
    z-index: 60;
  }
  /* In step with the folding time strip. */
  @media (max-width: 899px) {
    .zen-frame {
      transition: border-bottom-width var(--dur-fast) var(--ease-out);
    }
  }
  .zen-frame i {
    position: absolute;
    width: var(--viewport-r);
    height: var(--viewport-r);
  }
  .zen-frame i:nth-child(1) {
    top: 0;
    left: 0;
    background: radial-gradient(circle at 100% 100%, transparent calc(var(--viewport-r) - 0.5px), var(--mantle) var(--viewport-r));
  }
  .zen-frame i:nth-child(2) {
    top: 0;
    right: 0;
    background: radial-gradient(circle at 0% 100%, transparent calc(var(--viewport-r) - 0.5px), var(--mantle) var(--viewport-r));
  }
  .zen-frame i:nth-child(3) {
    bottom: 0;
    left: 0;
    background: radial-gradient(circle at 100% 0%, transparent calc(var(--viewport-r) - 0.5px), var(--mantle) var(--viewport-r));
  }
  .zen-frame i:nth-child(4) {
    bottom: 0;
    right: 0;
    background: radial-gradient(circle at 0% 0%, transparent calc(var(--viewport-r) - 0.5px), var(--mantle) var(--viewport-r));
  }
</style>
