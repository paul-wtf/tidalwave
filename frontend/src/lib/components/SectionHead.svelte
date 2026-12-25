<script lang="ts">
  let { title, href }: { title: string; href?: string } = $props();
</script>

<div class="head">
  <h2>{title}</h2>
  {#if href}<a {href}>View all →</a>{/if}
</div>

<style>
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 14px;
  }
  h2 {
    min-width: 0;
    font-size: 19px;
    letter-spacing: -0.02em;
  }
  a {
    color: var(--text-dim);
    font-size: 11px;
    text-decoration: none;
    white-space: nowrap;
  }
  a:hover {
    color: var(--accent-text);
  }
</style>
