import type { ArtistCount, AlbumCount, SortBy, TrackCount } from '#lib/api/client.ts';
import { artistHref, albumHref, trackHref } from '#lib/links.ts';

export type ListItem = {
  label: string;
  count: number;
  query?: string;
  href?: string;
  image?: string | null;
  rank?: number;
};

export type NamedAlbum = AlbumCount & { album: string };

export const isNamed = (a: AlbumCount): a is NamedAlbum => a.album !== null;

export const artistItems = (rows: ArtistCount[], base: string, sort: SortBy = 'listens'): ListItem[] =>
  rows.map((r) => ({
    label: r.artist,
    count: sort === 'time' ? (r.seconds ?? 0) : r.count,
    query: r.artist,
    href: artistHref(base, r.artist),
    image: r.image_url
  }));

export const trackItems = (rows: TrackCount[], base: string, sort: SortBy = 'listens'): ListItem[] =>
  rows.map((r) => ({
    label: `${r.track} — ${r.artist}`,
    count: sort === 'time' ? (r.seconds ?? 0) : r.count,
    query: `${r.artist} ${r.track}`,
    href: trackHref(base, r.artist, r.track),
    image: r.image_url
  }));

/** For a page that already names the artist. */
export const trackTitleItems = (rows: TrackCount[], base: string): ListItem[] =>
  trackItems(rows, base).map((item, i) => ({ ...item, label: rows[i].track }));

export const albumItems = (rows: AlbumCount[], base: string, sort: SortBy = 'listens'): ListItem[] =>
  rows.map((r) => ({
    label: `${r.album ?? 'Unknown album'} — ${r.artist}`,
    count: sort === 'time' ? (r.seconds ?? 0) : r.count,
    query: r.album ?? r.artist,
    href: r.album == null ? artistHref(base, r.artist) : albumHref(base, r.artist, r.album),
    image: r.image_url
  }));
