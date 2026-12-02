function href(base: string, path: string, params: Record<string, string>): string {
  return `${base}/${path}?${new URLSearchParams(params)}`;
}

export const artistHref = (base: string, artist: string) => href(base, 'artist', { artist });

export const albumHref = (base: string, artist: string, album: string) =>
  href(base, 'album', { artist, album });

export const trackHref = (base: string, artist: string, track: string) =>
  href(base, 'track', { artist, track });

export const genreHref = (base: string, genre: string) => href(base, 'genre', { genre });

export function historyHref(
  base: string,
  params: Record<string, string | undefined | null> = {}
): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v != null && v !== '') q.set(k, v);
  }
  const s = q.toString();
  return s ? `${base}/history?${s}` : `${base}/history`;
}
