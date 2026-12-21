package stats

import (
	"context"
	"sort"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

// Matches the frontend trend chart rule: days up to ~1 quarter, months beyond.
const dayBucketSpan = 92 * 24 * time.Hour

type RaceArtist struct {
	Artist   string  `json:"artist"`
	ImageURL *string `json:"image_url"`
	Totals   []int   `json:"totals"`
}

type ArtistRaceResult struct {
	Bucket  string       `json:"bucket"`
	Sort    SortBy       `json:"sort"`
	Periods []string     `json:"periods"`
	Artists []RaceArtist `json:"artists"`
}

func bucketFor(ctx context.Context, q db.Querier, scope Scope) (string, error) {
	start, end := scope.Since, scope.Until
	if start == nil || end == nil {
		var w db.WhereBuilder
		ApplyScope(&w, scope)
		var first, last *time.Time
		err := q.QueryRow(ctx,
			`SELECT MIN(listens.played_at), MAX(listens.played_at) FROM listens WHERE `+w.SQL(),
			w.Args()...,
		).Scan(&first, &last)
		if err != nil {
			return "", err
		}
		if start == nil {
			start = first
		}
		if end == nil {
			end = last
		}
	}
	if start == nil || end == nil {
		return "day", nil
	}
	if end.Sub(*start) <= dayBucketSpan {
		return "day", nil
	}
	return "month", nil
}

type racePlay struct {
	artist string
	n      int
}

type raceFrame struct {
	period time.Time
	plays  []racePlay
}

func ArtistRace(ctx context.Context, q db.Querier, scope Scope, bucket string, limit int, sortBy SortBy) (ArtistRaceResult, error) {
	if limit <= 0 {
		limit = 10
	}
	if sortBy == "" {
		sortBy = SortListens
	}
	if bucket == "" {
		var err error
		bucket, err = bucketFor(ctx, q, scope)
		if err != nil {
			return ArtistRaceResult{}, err
		}
	}

	var w db.WhereBuilder
	bucketArg := w.Arg(bucket)
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)

	periodExpr := `date_trunc(` + bucketArg + `, timezone(` + tzArg + `, listens.played_at))`
	metricExpr := `COUNT(*)`
	if sortBy == SortTime {
		metricExpr = `COALESCE(SUM(listens.duration_sec), 0)`
	}

	sql := `SELECT ` + periodExpr + ` AS period, listens.artist, ` + metricExpr + `
		FROM listens
		WHERE ` + w.SQL() + `
		GROUP BY period, listens.artist
		ORDER BY period ASC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return ArtistRaceResult{}, err
	}
	defer rows.Close()

	var frames []raceFrame
	for rows.Next() {
		var period time.Time
		var artist string
		var n int
		if err := rows.Scan(&period, &artist, &n); err != nil {
			return ArtistRaceResult{}, err
		}
		if len(frames) == 0 || !frames[len(frames)-1].period.Equal(period) {
			frames = append(frames, raceFrame{period: period})
		}
		frames[len(frames)-1].plays = append(frames[len(frames)-1].plays, racePlay{artist: artist, n: n})
	}
	if err := rows.Err(); err != nil {
		return ArtistRaceResult{}, err
	}

	totals := map[string]int{}
	var leaders []string
	racers := map[string]struct{}{}
	for _, f := range frames {
		candidateSet := make(map[string]struct{}, len(leaders)+len(f.plays))
		for _, a := range leaders {
			candidateSet[a] = struct{}{}
		}
		for _, p := range f.plays {
			totals[p.artist] += p.n
			candidateSet[p.artist] = struct{}{}
		}
		candidates := make([]string, 0, len(candidateSet))
		for a := range candidateSet {
			candidates = append(candidates, a)
		}
		sort.Slice(candidates, func(i, j int) bool {
			if totals[candidates[i]] != totals[candidates[j]] {
				return totals[candidates[i]] > totals[candidates[j]]
			}
			return candidates[i] < candidates[j]
		})
		if len(candidates) > limit {
			candidates = candidates[:limit]
		}
		leaders = candidates
		for _, a := range leaders {
			racers[a] = struct{}{}
		}
	}

	running := make(map[string]int, len(racers))
	series := make(map[string][]int, len(racers))
	for a := range racers {
		series[a] = make([]int, 0, len(frames))
	}
	for _, f := range frames {
		for _, p := range f.plays {
			if _, ok := racers[p.artist]; ok {
				running[p.artist] += p.n
			}
		}
		for a := range racers {
			series[a] = append(series[a], running[a])
		}
	}

	covers := map[string]*string{}
	if len(racers) > 0 {
		racerList := make([]string, 0, len(racers))
		for a := range racers {
			racerList = append(racerList, a)
		}
		var cw db.WhereBuilder
		coverSQL := ArtistCoverSubquery(&cw, scope, nil)
		inArg := cw.Arg(racerList)
		cRows, err := q.Query(ctx,
			`SELECT cover.artist, cover.image_url FROM (`+coverSQL+`) AS cover WHERE cover.artist = ANY(`+inArg+`)`,
			cw.Args()...,
		)
		if err != nil {
			return ArtistRaceResult{}, err
		}
		defer cRows.Close()
		for cRows.Next() {
			var artist string
			var url *string
			if err := cRows.Scan(&artist, &url); err != nil {
				return ArtistRaceResult{}, err
			}
			covers[artist] = url
		}
		if err := cRows.Err(); err != nil {
			return ArtistRaceResult{}, err
		}
	}

	orderedRacers := make([]string, 0, len(racers))
	for a := range racers {
		orderedRacers = append(orderedRacers, a)
	}
	sort.Slice(orderedRacers, func(i, j int) bool {
		if totals[orderedRacers[i]] != totals[orderedRacers[j]] {
			return totals[orderedRacers[i]] > totals[orderedRacers[j]]
		}
		return orderedRacers[i] < orderedRacers[j]
	})

	periods := make([]string, len(frames))
	for i, f := range frames {
		periods[i] = NaiveISO(f.period)
	}
	artists := make([]RaceArtist, len(orderedRacers))
	for i, a := range orderedRacers {
		artists[i] = RaceArtist{
			Artist:   a,
			ImageURL: covers[a],
			Totals:   series[a],
		}
	}

	return ArtistRaceResult{
		Bucket:  bucket,
		Sort:    sortBy,
		Periods: periods,
		Artists: artists,
	}, nil
}
