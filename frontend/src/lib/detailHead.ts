import type { SortBy } from '#lib/api/client.ts';
import { formatCount, formatDuration, formatLongDate } from '#lib/format.ts';
import type { SentencePart } from '#lib/overview.ts';

const counted = (n: number, noun: string) => `${formatCount(n)} ${noun}${n === 1 ? '' : 's'}`;

export function detailSentence({ listens, seconds, rank, artists }: {
  listens: number; seconds: number; rank?: number | null; artists?: number;
}): SentencePart[] {
  if (listens === 0) return [{ text: 'No plays in this range.' }];
  const parts: SentencePart[] = [
    { text: counted(listens, 'play'), strong: true },
    { text: seconds > 0 ? `, ${formatDuration(seconds)} listened.` : '.' }
  ];
  if (rank != null) {
    parts.push({ text: ' ' }, { text: `Number\u00a0${formatCount(rank)}`, strong: true }, { text: ' in this range.' });
  }
  if (artists !== undefined) parts.push({ text: ` ${counted(artists, 'artist')}.` });
  return parts;
}

const NOUNS = { artists: 'artist', tracks: 'track', albums: 'album' };

export function listSentence(
  kind: 'artists' | 'tracks' | 'albums', count: number, top: string | null, sort: SortBy
): SentencePart[] {
  if (count === 0) return [{ text: 'Nothing played in this range.' }];
  const parts: SentencePart[] = [
    { text: counted(count, NOUNS[kind]), strong: true }, { text: ' in this range.' }
  ];
  const most = sort === 'time' ? 'time' : 'played';
  if (top) parts.push({ text: ` Most ${most}: ` }, { text: top, strong: true }, { text: '.' });
  return parts;
}

/** In px: one less for every character beyond 16. */
export function titleSize(name: string): number {
  return Math.min(84, Math.max(40, 100 - name.length));
}

/** A line may break between the two dates, but never inside one. */
export function heardLine(first: string, last: string, tz: string | null): string {
  const day = (iso: string) => formatLongDate(iso, tz).replaceAll(' ', '\u00a0');
  return `first heard ${day(first)} · last heard ${day(last)}`;
}
