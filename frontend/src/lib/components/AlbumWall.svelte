<script lang="ts">
  import type { AlbumCount } from '#lib/api/client.ts';
  import { isNamed } from '#lib/listItems.ts';
  import { phone } from '#lib/stores/shell.ts';
  import AlbumTile from './AlbumTile.svelte';

  let { albums, base = '' }: { albums: AlbumCount[]; base?: string } = $props();

  const AREAS = [
    '1 / 1 / 4 / 4', '1 / 4 / 3 / 6', '3 / 4 / 5 / 6', '1 / 6 / 2 / 7', '2 / 6 / 3 / 7',
    '3 / 6 / 4 / 7', '4 / 6 / 5 / 7', '4 / 1 / 5 / 2', '4 / 2 / 5 / 3', '4 / 3 / 5 / 4'
  ];

  const tiles = $derived(albums.filter(isNamed).slice(0, AREAS.length));

  const columns = $derived($phone ? 3 : 6);
  const large = $derived($phone ? 1 : 3);
  const area = (i: number, narrow: boolean) => (narrow ? (i === 0 ? 'span 2 / span 2' : 'auto') : AREAS[i]);
</script>

<div class="box">
  <div
    class="wall"
    data-testid="wall"
    style="--columns: {columns}; grid-template-columns: repeat({columns}, var(--cell))"
  >
    {#each tiles as album, i (`${album.artist}\n${album.album}`)}
      <AlbumTile
        {album}
        {base}
        rank={i + 1}
        cover={118}
        nameSize={i === 0 ? 24 : 16}
        small={i >= large}
        area={area(i, $phone)}
      />
    {/each}
  </div>
</div>

<style>
  .box {
    container-type: inline-size;
    /* size containment would otherwise make the wall 0 px wide in an auto-sized column */
    contain-intrinsic-inline-size: 738px;
    min-width: 0;
  }
  .wall {
    --cell: min(118px, calc((100cqw - (var(--columns) - 1) * 6px) / var(--columns)));
    display: grid;
    grid-auto-rows: var(--cell);
    gap: 6px;
  }
</style>
