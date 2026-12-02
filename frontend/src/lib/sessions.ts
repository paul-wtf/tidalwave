import type { RecentItem } from '#lib/api/client.ts';

export const SESSION_GAP_MS = 30 * 60 * 1000;

export interface ListenSession {
  id: string;
  start: string;
  end: string;
  items: RecentItem[];
  seconds: number;
}

/**
 * Group newest-first listens into listening sessions separated by gaps larger
 * than 30 minutes, matching backend/src/tidalwave/stats/insights.py.
 */
export function groupSessions(items: RecentItem[], gapMs = SESSION_GAP_MS): ListenSession[] {
  if (items.length === 0) return [];
  const groups: RecentItem[][] = [];
  let current: RecentItem[] = [items[0]];
  for (let i = 1; i < items.length; i++) {
    const prevMs = Date.parse(items[i - 1].played_at);
    const nextMs = Date.parse(items[i].played_at);
    if (Number.isFinite(prevMs) && Number.isFinite(nextMs) && prevMs - nextMs > gapMs) {
      groups.push(current);
      current = [items[i]];
    } else {
      current.push(items[i]);
    }
  }
  groups.push(current);
  return groups.map((group) => {
    const start = group[group.length - 1].played_at;
    const end = group[0].played_at;
    const seconds = group.reduce((sum, item) => sum + (item.duration_sec ?? 0), 0);
    return {
      id: `${start}:${group[group.length - 1].id ?? group.length}`,
      start,
      end,
      items: group,
      seconds
    };
  });
}

export function matchesSession(session: ListenSession, targetIso: string | null): boolean {
  if (!targetIso) return false;
  if (session.start === targetIso || session.end === targetIso) return true;
  const targetMs = Date.parse(targetIso);
  const startMs = Date.parse(session.start);
  const endMs = Date.parse(session.end);
  if (!Number.isFinite(targetMs) || !Number.isFinite(startMs) || !Number.isFinite(endMs)) {
    return false;
  }
  return targetMs >= startMs - 60_000 && targetMs <= endMs + 60_000;
}
