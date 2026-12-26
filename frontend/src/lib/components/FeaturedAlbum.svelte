<script lang="ts">
  import type { NamedAlbum } from '#lib/listItems.ts';
  import AlbumTile from './AlbumTile.svelte';
  import PlatformLinks from './PlatformLinks.svelte';

  let { album, base = '', rank = 1 }: { album: NamedAlbum; base?: string; rank?: number } = $props();
</script>

<div class="featured">
  <div class="square">
    <AlbumTile {album} {base} {rank} cover={236} nameSize={20} />
  </div>
  <PlatformLinks
    query={`${album.artist} ${album.album}`}
    match={{ type: 'album', artist: album.artist, title: album.album }}
  />
</div>

<style>
  .featured {
    display: grid;
    gap: 8px;
    width: min(236px, 100%);
  }
  .square {
    display: grid;
    grid-template: minmax(0, 1fr) / minmax(0, 1fr);
    aspect-ratio: 1;
  }
</style>
