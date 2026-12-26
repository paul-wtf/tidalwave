<script lang="ts">
  import { formatCount } from '#lib/format.ts';
  import { albumHref } from '#lib/links.ts';
  import type { NamedAlbum } from '#lib/listItems.ts';
  import Cover from './Cover.svelte';

  let { album, rank, base = '', cover, nameSize = 16, small = false, area = 'auto' }: {
    album: NamedAlbum;
    rank: number;
    base?: string;
    cover: number;
    nameSize?: number;
    small?: boolean;
    area?: string;
  } = $props();

  const plays = $derived(`${formatCount(album.count)} ${album.count === 1 ? 'play' : 'plays'}`);
</script>

<a
  class="tile"
  class:small
  style="--name-size: {nameSize}px; grid-area: {area}"
  href={albumHref(base, album.artist, album.album)}
  aria-label="{album.album} by {album.artist}, {plays}"
>
  <Cover src={album.image_url} alt="" size={cover} />
  <span class="rank" data-testid="rank">{rank}</span>
  <span class="cap">
    <b>{album.album}</b>
    <span class="by"><span class="artist">{album.artist}</span><span>· {plays}</span></span>
  </span>
</a>

<style>
  .tile {
    /* the scrim is dark in both themes, so what lies on it does not follow the theme */
    --on-scrim: #cdd6f4;
    --on-scrim-muted: #a6adc8;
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
    font-size: var(--name-size);
    letter-spacing: -0.02em;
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
