<script lang="ts">
  let { small = false, onclick }: { small?: boolean; onclick?: () => void } = $props();
</script>

<a class:small href="/" {onclick}>
  <span aria-hidden="true"></span>
  tidalwave
</a>

<style>
  a {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    color: var(--text);
    font-family: var(--font-display);
    font-size: 21px;
    font-weight: 700;
    letter-spacing: -0.02em;
    text-decoration: none;
  }
  .small {
    gap: 7px;
    font-size: 17px;
  }
  span {
    width: 11px;
    height: 11px;
    border-radius: 2px;
    background: var(--accent);
  }
</style>
