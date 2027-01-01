<script lang="ts">
  import { api } from '#lib/api/client.ts';
</script>

<a class="connect" href={api.loginUrl()}>Sign in with Tidal</a>

<style>
  .connect {
    display: inline-block;
    background: var(--accent-text);
    color: var(--accent-contrast);
    font-weight: 700;
    padding: 0.8rem 1.6rem;
    border-radius: var(--r-sm);
    text-decoration: none;
    transition: background var(--dur-fast) var(--ease-out);
  }
  @media (hover: hover) {
    .connect:hover {
      background: var(--accent);
    }
  }
  .connect:focus-visible {
    outline-offset: 3px;
  }
</style>
