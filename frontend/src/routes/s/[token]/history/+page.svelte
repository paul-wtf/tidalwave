<script lang="ts">
  import HistoryPage from '#lib/components/HistoryPage.svelte';
  let { data }: { data: { token: string } } = $props();
</script>

<svelte:head><title>History — tidalwave</title></svelte:head>
<HistoryPage token={data.token} errorMessage="This share link is invalid or has been revoked." />
