<script lang="ts">
  let { title, note, tip }: { title: string; note?: string; tip: string | null } = $props();
</script>

<div class="head">
  <h3>{title}</h3>
  {#if note}<small>{note}</small>{/if}
  {#if tip}<span class="tip" role="status">{tip}</span>{/if}
</div>

<style>
  /* The padding is the line of the tip, held free so that nothing moves when it appears. */
  .head {
    position: relative;
    margin-bottom: 4px;
    padding-bottom: 26px;
  }
  h3 {
    font-size: 19px;
    letter-spacing: -0.02em;
  }
  small {
    display: block;
    font-size: 11px;
    color: var(--text-dim);
  }
  .tip {
    position: absolute;
    right: 0;
    bottom: 0;
    white-space: nowrap;
    font-size: 0.75rem;
    color: var(--accent-text);
    background: var(--surface0);
    padding: 0.15rem 0.5rem;
    border-radius: var(--r-xs);
  }
</style>
