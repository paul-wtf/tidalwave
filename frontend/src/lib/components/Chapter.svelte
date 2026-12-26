<script lang="ts">
  import type { Snippet } from 'svelte';

  let { id, title, subtitle, children }:
    { id: string; title: string; subtitle: string; children?: Snippet } = $props();

  const titleId = $props.id();
</script>

<!-- SvelteKit focuses the target of a link that is followed again, which only works with a tabindex. -->
<section {id} aria-labelledby={titleId} tabindex="-1">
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
    outline: none;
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
