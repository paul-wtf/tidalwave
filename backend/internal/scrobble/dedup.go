package scrobble

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
)

const (
	DedupWindow = 10 * time.Minute
	dedupChunk  = 10_000
)

type PlayKey struct {
	ArtistRaw string
	Artist    string
	Track     string
	PlayedAt  time.Time
}

type CoveredOptions struct {
	SkipTokenID *int
	OnlySource  *string
}

type matchPair struct {
	diff     time.Duration
	idx      int
	listenID int
}

func artistKeys(names ...string) map[string]struct{} {
	keys := make(map[string]struct{}, len(names)*2)
	for _, name := range names {
		keys[spellings.SpellingKey(name)] = struct{}{}
		for _, part := range matching.SplitArtists(name) {
			keys[spellings.SpellingKey(part)] = struct{}{}
		}
	}
	return keys
}

func setsIntersect(a, b map[string]struct{}) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
}

func Covered(ctx context.Context, q db.Querier, userID int, plays []PlayKey, opts CoveredOptions) (map[int]struct{}, error) {
	found := make(map[int]struct{})
	if len(plays) == 0 {
		return found, nil
	}

	window := pgtype.Interval{Microseconds: DedupWindow.Microseconds(), Valid: true}
	var pairs []matchPair

	for start := 0; start < len(plays); start += dedupChunk {
		end := min(start+dedupChunk, len(plays))
		indices := make([]int32, end-start)
		times := make([]time.Time, end-start)
		for i := start; i < end; i++ {
			indices[i-start] = int32(i)
			times[i-start] = plays[i].PlayedAt
		}

		var where db.WhereBuilder
		where.Add("l.user_id = ?", userID)
		if opts.SkipTokenID != nil {
			where.Add("(l.scrobble_token_id IS NULL OR l.scrobble_token_id != ?)", *opts.SkipTokenID)
		}
		if opts.OnlySource != nil {
			where.Add("l.source = ?", *opts.OnlySource)
		}

		idxArg := where.Arg(indices)
		timeArg := where.Arg(times)
		winArg := where.Arg(window)

		query := `
			SELECT p.i, l.id, l.artist, l.artist_raw, l.track_title, l.track_title_raw, l.played_at
			FROM unnest(` + idxArg + `::int[], ` + timeArg + `::timestamptz[]) AS p(i, t)
			JOIN listens l ON l.played_at >= p.t - ` + winArg + `::interval
			              AND l.played_at <= p.t + ` + winArg + `::interval
			WHERE ` + where.SQL()

		rows, err := q.Query(ctx, query, where.Args()...)
		if err != nil {
			return nil, err
		}

		for rows.Next() {
			var (
				i         int
				listenID  int
				artist    string
				artistRaw string
				title     string
				titleRaw  string
				playedAt  time.Time
			)
			if err := rows.Scan(&i, &listenID, &artist, &artistRaw, &title, &titleRaw, &playedAt); err != nil {
				rows.Close()
				return nil, err
			}
			play := plays[i]
			ptk := spellings.TrackKey(play.Track)
			if ptk != spellings.TrackKey(title) && ptk != spellings.TrackKey(titleRaw) {
				continue
			}
			if !setsIntersect(artistKeys(artist, artistRaw), artistKeys(play.Artist, play.ArtistRaw)) {
				continue
			}
			diff := playedAt.Sub(play.PlayedAt)
			if diff < 0 {
				diff = -diff
			}
			pairs = append(pairs, matchPair{diff: diff, idx: i, listenID: listenID})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	slices.SortFunc(pairs, func(a, b matchPair) int {
		if c := cmp.Compare(a.diff, b.diff); c != 0 {
			return c
		}
		if c := cmp.Compare(a.idx, b.idx); c != 0 {
			return c
		}
		return cmp.Compare(a.listenID, b.listenID)
	})

	used := make(map[int]struct{})
	for _, p := range pairs {
		if _, ok := found[p.idx]; ok {
			continue
		}
		if _, ok := used[p.listenID]; ok {
			continue
		}
		found[p.idx] = struct{}{}
		used[p.listenID] = struct{}{}
	}
	return found, nil
}
