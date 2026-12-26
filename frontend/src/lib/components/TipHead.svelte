<script lang="ts">
  import SectionHead from './SectionHead.svelte';

  let { title, note, tip }: { title: string; note?: string; tip: string | null } = $props();
</script>

<div class="head">
  <SectionHead {title} {note} level={3} />
  {#if tip}<span class="tip" role="status">{tip}</span>{/if}
</div>

<style>
  /* The padding holds the line of the tip free, so that nothing moves when it appears. */
  .head {
    position: relative;
    padding-bottom: 16px;
  }
  .tip {
    position: absolute;
    right: 0;
    bottom: 4px;
    white-space: nowrap;
    font-size: 0.75rem;
    color: var(--accent-text);
    background: var(--surface0);
    padding: 0.15rem 0.5rem;
    border-radius: var(--r-xs);
  }
</style>
