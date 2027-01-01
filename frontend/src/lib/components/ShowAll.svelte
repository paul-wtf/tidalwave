<script lang="ts">
  import { formatCount } from '#lib/format.ts';

  let { total, expanded, onclick }: { total: number; expanded: boolean; onclick: () => void } = $props();
</script>

<button type="button" aria-expanded={expanded} {onclick}>
  {expanded ? 'show less' : `show all (${formatCount(total)})`}
</button>

<style>
  button {
    margin-top: 0.5rem;
    padding: 0.22rem 0.55rem;
    border: 0;
    border-radius: var(--r-xs);
    background: var(--surface0);
    color: var(--text);
    font: inherit;
    font-size: 0.75rem;
    cursor: pointer;
  }
  @media (hover: hover) {
    button:hover {
      color: var(--accent-text);
      text-decoration: underline;
      text-underline-offset: 3px;
    }
  }
</style>
