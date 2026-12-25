<script lang="ts">
  import type { Snippet } from 'svelte';
  import { statsApi } from '#lib/api/client.ts';
  import { sharedSections } from '#lib/sections.ts';
  import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
  import Shell from '#lib/components/Shell.svelte';

  let { data, children }: { data: { token: string }; children?: Snippet } = $props();

  let latestYear = $state<number | null>(null);

  // Before the page renders, so that it never asks for the dates of another share.
  $effect.pre(() => {
    void data.token;
    sharedRange.set(null);
    sharedScope.set(null);
  });

  $effect(() => {
    latestYear = null;
    statsApi(data.token)
      .years()
      .then((years) => (latestYear = years[0]?.year ?? null))
      .catch(() => (latestYear = null));
  });
</script>

<Shell token={data.token} links={sharedSections(data.token, latestYear)}>
  {@render children?.()}
</Shell>
