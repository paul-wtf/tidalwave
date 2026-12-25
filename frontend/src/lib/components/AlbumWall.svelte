<script lang="ts">
  import type { AlbumCount } from '#lib/api/client.ts';
  import { formatCount } from '#lib/format.ts';
  import { albumHref } from '#lib/links.ts';
  import { phone } from '#lib/stores/shell.ts';
  import Cover from './Cover.svelte';

  let { albums, base = '' }: { albums: AlbumCount[]; base?: string } = $props();

  const AREAS = [
    '1 / 1 / 4 / 4', '1 / 4 / 3 / 6', '3 / 4 / 5 / 6', '1 / 6 / 2 / 7', '2 / 6 / 3 / 7',
    '3 / 6 / 4 / 7', '4 / 6 / 5 / 7', '4 / 1 / 5 / 2', '4 / 2 / 5 / 3', '4 / 3 / 5 / 4'
  ];

  const tiles = $derived(
    albums.filter((a): a is AlbumCount & { album: string } => a.album !== null).slice(0, AREAS.length)
  );

  const columns = $derived($phone ? 3 : 6);
  const large = $derived($phone ? 1 : 3);
  const area = (i: number, narrow: boolean) => (narrow ? (i === 0 ? 'span 2 / span 2' : 'auto') : AREAS[i]);

  const plays = (n: number) => `${formatCount(n)} ${n === 1 ? 'play' : 'plays'}`;
</script>

<div class="box">
  <div
    class="wall"
    data-testid="wall"
    style="--columns: {columns}; grid-template-columns: repeat({columns}, var(--cell))"
  >
    {#each tiles as a, i (`${a.artist}\n${a.album}`)}
      <a
        class="tile"
        class:first={i === 0}
        class:small={i >= large}
        style="grid-area: {area(i, $phone)}"
        href={albumHref(base, a.artist, a.album)}
        aria-label="{a.album} by {a.artist}, {plays(a.count)}"
      >
        <Cover src={a.image_url} alt="" size={118} />
        <span class="rank" data-testid="rank">{i + 1}</span>
        <span class="cap">
          <b>{a.album}</b>
          <span class="by"><span class="artist">{a.artist}</span><span>· {plays(a.count)}</span></span>
        </span>
      </a>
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
    /* the scrim is dark in both themes, so what lies on it does not follow the theme */
    --on-scrim: #cdd6f4;
    --on-scrim-muted: #a6adc8;
    --cell: min(118px, calc((100cqw - (var(--columns) - 1) * 6px) / var(--columns)));
    display: grid;
    grid-auto-rows: var(--cell);
    gap: 6px;
  }
  .tile {
    position: relative;
    min-width: 0;
    overflow: hidden;
    border-radius: var(--r-sm);
    background: var(--surface0);
    color: var(--on-scrim);
    text-decoration: none;
  }
  .tile:focus-visible {
    border-radius: var(--r-sm);
  }
  .tile :global(img),
  .tile :global(.placeholder) {
    width: 100% !important;
    height: 100% !important;
    border-radius: 0;
  }
  .rank {
    position: absolute;
    top: 7px;
    left: 7px;
    display: grid;
    place-items: center;
    min-width: 22px;
    height: 22px;
    padding: 0 6px;
    border-radius: var(--r-xs);
    background: #11111be6;
    font-size: 11.5px;
    font-weight: 700;
  }
  .cap {
    position: absolute;
    right: 0;
    bottom: 0;
    left: 0;
    padding: 60px 14px 11px;
    background: linear-gradient(transparent, #0b0b12e6 55%, #0b0b12f5);
    line-height: 1.3;
  }
  b {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
    font-size: 16px;
    letter-spacing: -0.02em;
  }
  .first b {
    font-size: 24px;
  }
  .by {
    display: flex;
    gap: 0.5ch;
    color: var(--on-scrim-muted);
    font-size: 11.5px;
    white-space: nowrap;
  }
  .artist {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .small .cap {
    padding: 20px 8px 7px;
    opacity: 0;
    transition: opacity var(--dur-fast);
  }
  .small:hover .cap,
  .small:focus-visible .cap {
    opacity: 1;
  }
  .small b {
    display: block;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 11px;
  }
  .small .by {
    font-size: 10px;
  }
  /* without hover only the album name fits a small tile */
  @media (hover: none) {
    .small .cap {
      opacity: 1;
    }
    .small .by {
      display: none;
    }
  }
</style>
