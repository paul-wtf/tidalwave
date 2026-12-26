<script lang="ts">
  import type { NamedAlbum } from '#lib/listItems.ts';
  import AlbumTile from './AlbumTile.svelte';

  let { album, base = '', rank = 1 }: { album: NamedAlbum; base?: string; rank?: number } = $props();
</script>

<div class="featured">
  <AlbumTile {album} {base} {rank} cover={236} nameSize={20} />
</div>

<style>
  .featured {
    display: grid;
    grid-template: minmax(0, 1fr) / minmax(0, 1fr);
    width: min(236px, 100%);
    aspect-ratio: 1;
  }
</style>
