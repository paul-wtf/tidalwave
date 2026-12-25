<script lang="ts">
  import type { Snippet } from 'svelte';

  let { id, title, subtitle, children }:
    { id: string; title: string; subtitle: string; children?: Snippet } = $props();

  const titleId = $props.id();
</script>

<section {id} aria-labelledby={titleId}>
  <div class="title">
    <h2 id={titleId}>{title}</h2>
    <span>{subtitle}</span>
  </div>
  {@render children?.()}
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 30px;
    scroll-margin-top: 20px;
  }
  .title {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 14px;
  }
  h2 {
    font-size: 30px;
    font-weight: 800;
    letter-spacing: -0.04em;
    line-height: 1;
  }
  span {
    color: var(--text-dim);
    font-size: 12px;
  }
</style>
