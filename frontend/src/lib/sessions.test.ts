import { describe, it, expect } from 'vitest';
import { groupSessions, matchesSession } from './sessions';
import type { RecentItem } from './api/client';

const item = (id: number, played_at: string, duration_sec: number | null = 180): RecentItem => ({
  id,
  track: `Track ${id}`,
  artist: 'Artist',
  album: 'Album',
  played_at,
  duration_sec,
  source: 'lastfm',
  image_url: null
});

describe('groupSessions', () => {
  it('returns an empty list for empty input', () => {
    expect(groupSessions([])).toEqual([]);
  });

  it('splits listens separated by more than 30 minutes into distinct sessions', () => {
    const listens = [
      item(4, '2026-10-05T15:00:00Z', 240),
      item(3, '2026-10-05T14:55:00Z', 180),
      // 45-minute break
      item(2, '2026-10-05T14:10:00Z', 200),
      item(1, '2026-10-05T13:40:00Z', null) // exactly 30 minutes: stays in same session
    ];
    const sessions = groupSessions(listens);
    expect(sessions).toHaveLength(2);
    expect(sessions[0].items.map((i) => i.id)).toEqual([4, 3]);
    expect(sessions[0].start).toBe('2026-10-05T14:55:00Z');
    expect(sessions[0].end).toBe('2026-10-05T15:00:00Z');
    expect(sessions[0].seconds).toBe(420);

    expect(sessions[1].items.map((i) => i.id)).toEqual([2, 1]);
    expect(sessions[1].start).toBe('2026-10-05T13:40:00Z');
    expect(sessions[1].end).toBe('2026-10-05T14:10:00Z');
    expect(sessions[1].seconds).toBe(200);
  });

  it('matches a session by its start timestamp or an instant inside the session', () => {
    const [session] = groupSessions([
      item(2, '2026-10-05T10:15:00Z'),
      item(1, '2026-10-05T10:00:00Z')
    ]);
    expect(matchesSession(session, '2026-10-05T10:00:00Z')).toBe(true);
    expect(matchesSession(session, '2026-10-05T10:08:00Z')).toBe(true);
    expect(matchesSession(session, '2026-10-05T12:00:00Z')).toBe(false);
    expect(matchesSession(session, null)).toBe(false);
  });
});
