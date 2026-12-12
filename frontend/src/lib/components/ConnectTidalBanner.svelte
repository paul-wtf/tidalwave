<script lang="ts">
  import { api } from '#lib/api/client.ts';
  import { auth } from '#lib/stores/auth.ts';
</script>

{#if $auth.user && $auth.user.tidal_user_id == null}
  <div class="banner" role="alert">
    <span>Connect your Tidal account to keep signing in.</span>
    <a href={api.loginUrl('attach')}>Connect Tidal</a>
  </div>
{/if}

<style>
  .banner {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding: 0.6rem 1.5rem;
    background: var(--surface0);
    color: var(--text);
    font-size: 0.88rem;
  }
  a {
    color: var(--accent-text);
    font-weight: 600;
  }
</style>
