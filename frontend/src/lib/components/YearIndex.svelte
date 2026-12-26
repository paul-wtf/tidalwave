<script lang="ts">
  import { goto } from '$app/navigation';
  import { statsApi } from '#lib/api/client.ts';
  import PageHead from './PageHead.svelte';

  let { token }: { token?: string } = $props();

  let status = $state<'loading' | 'empty' | 'error'>('loading');

  $effect(() => {
    const base = token ? `/s/${token}` : '';
    statsApi(token)
      .years()
      .then((years) => {
        if (years.length === 0) status = 'empty';
        else void goto(`${base}/year/${years[0].year}`, { replace: true });
      })
      .catch(() => (status = 'error'));
  });
</script>

<PageHead eyebrow="year" title="Year">
  {#if status === 'empty'}
    <p>{token ? 'This share does not cover a whole year.' : 'No listens yet.'}</p>
  {:else if status === 'error'}
    <p>Could not load this page. Please try again.</p>
  {/if}
</PageHead>
