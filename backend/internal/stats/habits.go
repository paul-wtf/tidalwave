package stats

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const (
	topTasteGenres  = 6
	minRepeatStreak = 3
	repeatLimit     = 10
	openerLimit     = 5
	discoveryMonths = 24
)

type TasteSeriesItem struct {
	Name   string `json:"name"`
	Values []int  `json:"values"`
}

type TasteSeries struct {
	Periods []string          `json:"periods"`
	Series  []TasteSeriesItem `json:"series"`
}

type TasteEvolutionResult struct {
	Bucket  string      `json:"bucket"`
	Genres  TasteSeries `json:"genres"`
	Decades TasteSeries `json:"decades"`
}

type SessionOpener struct {
	Track  string `json:"track"`
	Artist string `json:"artist"`
	Count  int    `json:"count"`
}

type RepeatStreak struct {
	Track     string `json:"track"`
	Artist    string `json:"artist"`
	Count     int    `json:"count"`
	StartedAt string `json:"started_at"`
}

type MonthlyDiscovery struct {
	Month        string  `json:"month"`
	NewListens   int     `json:"new_listens"`
	TotalListens int     `json:"total_listens"`
	Rate         float64 `json:"rate"`
}

type HabitsResult struct {
	SessionCount      int                `json:"session_count"`
	AvgSessionMinutes float64            `json:"avg_session_minutes"`
	AvgSessionTracks  float64            `json:"avg_session_tracks"`
	TopOpeners        []SessionOpener    `json:"top_openers"`
	RepeatStreaks     []RepeatStreak     `json:"repeat_streaks"`
	MonthlyDiscovery  []MonthlyDiscovery `json:"monthly_discovery"`
}

func TasteEvolution(ctx context.Context, q db.Querier, scope Scope, bucket string) (TasteEvolutionResult, error) {
	if bucket == "" {
		bucket = "month"
	}

	var gw db.WhereBuilder
	gBucketArg := gw.Arg(bucket)
	gTZArg := gw.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&gw, scope)

	gPeriodExpr := `date_trunc(` + gBucketArg + `, timezone(` + gTZArg + `, listens.played_at))`
	genreSQL := `SELECT ` + gPeriodExpr + ` AS p, artist_tags.tags[1] AS g, COUNT(*) AS n
		FROM listens
		JOIN artist_tags ON artist_tags.artist = listens.artist
		WHERE ` + gw.SQL() + ` AND cardinality(artist_tags.tags) > 0
		GROUP BY p, g
		ORDER BY p ASC`

	gRows, err := q.Query(ctx, genreSQL, gw.Args()...)
	if err != nil {
		return TasteEvolutionResult{}, err
	}
	defer gRows.Close()

	genreTotals := map[string]int{}
	genreByPeriod := map[string]map[string]int{}
	for gRows.Next() {
		var p time.Time
		var g *string
		var n int
		if err := gRows.Scan(&p, &g, &n); err != nil {
			return TasteEvolutionResult{}, err
		}
		if g == nil || *g == "" {
			continue
		}
		pISO := p.Format("2006-01-02")
		genreTotals[*g] += n
		if genreByPeriod[pISO] == nil {
			genreByPeriod[pISO] = map[string]int{}
		}
		genreByPeriod[pISO][*g] += n
	}
	if err := gRows.Err(); err != nil {
		return TasteEvolutionResult{}, err
	}

	allGenres := make([]string, 0, len(genreTotals))
	for g := range genreTotals {
		allGenres = append(allGenres, g)
	}
	sort.Slice(allGenres, func(i, j int) bool {
		if genreTotals[allGenres[i]] != genreTotals[allGenres[j]] {
			return genreTotals[allGenres[i]] > genreTotals[allGenres[j]]
		}
		return allGenres[i] < allGenres[j]
	})

	topGenres := allGenres
	if len(topGenres) > topTasteGenres {
		topGenres = topGenres[:topTasteGenres]
	}
	topSet := make(map[string]struct{}, len(topGenres))
	for _, g := range topGenres {
		topSet[g] = struct{}{}
	}

	genrePeriods := make([]string, 0, len(genreByPeriod))
	for p := range genreByPeriod {
		genrePeriods = append(genrePeriods, p)
	}
	sort.Strings(genrePeriods)

	genreNames := append([]string(nil), topGenres...)
	if len(genreTotals) > len(topGenres) {
		genreNames = append(genreNames, "other")
	}
	genreSeries := make([]TasteSeriesItem, 0, len(genreNames))
	for _, name := range genreNames {
		vals := make([]int, len(genrePeriods))
		for i, p := range genrePeriods {
			if name == "other" {
				sum := 0
				for k, v := range genreByPeriod[p] {
					if _, ok := topSet[k]; !ok {
						sum += v
					}
				}
				vals[i] = sum
			} else {
				vals[i] = genreByPeriod[p][name]
			}
		}
		genreSeries = append(genreSeries, TasteSeriesItem{Name: name, Values: vals})
	}

	var dw db.WhereBuilder
	dBucketArg := dw.Arg(bucket)
	dTZArg := dw.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&dw, scope)

	dPeriodExpr := `date_trunc(` + dBucketArg + `, timezone(` + dTZArg + `, listens.played_at))`
	decadeSQL := `SELECT ` + dPeriodExpr + ` AS p, (album_years.year / 10 * 10) AS d, COUNT(*) AS n
		FROM listens
		JOIN album_years ON album_years.artist = listens.artist AND album_years.album = listens.album
		WHERE ` + dw.SQL() + ` AND listens.album IS NOT NULL AND album_years.year IS NOT NULL
		GROUP BY p, d
		ORDER BY p ASC, d ASC`

	dRows, err := q.Query(ctx, decadeSQL, dw.Args()...)
	if err != nil {
		return TasteEvolutionResult{}, err
	}
	defer dRows.Close()

	decadeByPeriod := map[string]map[int]int{}
	seenDecades := map[int]struct{}{}
	for dRows.Next() {
		var p time.Time
		var d *int
		var n int
		if err := dRows.Scan(&p, &d, &n); err != nil {
			return TasteEvolutionResult{}, err
		}
		if d == nil {
			continue
		}
		pISO := p.Format("2006-01-02")
		seenDecades[*d] = struct{}{}
		if decadeByPeriod[pISO] == nil {
			decadeByPeriod[pISO] = map[int]int{}
		}
		decadeByPeriod[pISO][*d] += n
	}
	if err := dRows.Err(); err != nil {
		return TasteEvolutionResult{}, err
	}

	decadePeriods := make([]string, 0, len(decadeByPeriod))
	for p := range decadeByPeriod {
		decadePeriods = append(decadePeriods, p)
	}
	sort.Strings(decadePeriods)

	sortedDecades := make([]int, 0, len(seenDecades))
	for dec := range seenDecades {
		sortedDecades = append(sortedDecades, dec)
	}
	sort.Ints(sortedDecades)

	decadeSeries := make([]TasteSeriesItem, 0, len(sortedDecades))
	for _, dec := range sortedDecades {
		vals := make([]int, len(decadePeriods))
		for i, p := range decadePeriods {
			vals[i] = decadeByPeriod[p][dec]
		}
		decadeSeries = append(decadeSeries, TasteSeriesItem{
			Name:   fmt.Sprintf("%ds", dec),
			Values: vals,
		})
	}

	return TasteEvolutionResult{
		Bucket:  bucket,
		Genres:  TasteSeries{Periods: genrePeriods, Series: genreSeries},
		Decades: TasteSeries{Periods: decadePeriods, Series: decadeSeries},
	}, nil
}

func ListeningHabits(ctx context.Context, q db.Querier, scope Scope) (HabitsResult, error) {
	var sw db.WhereBuilder
	sWhere := scopeConds(&sw, scope)

	sessSQL := `WITH stream AS (
		SELECT listens.id, listens.played_at, listens.duration_sec,
		       LAG(listens.played_at) OVER (ORDER BY listens.played_at, listens.id) AS prev_at
		FROM listens
		WHERE ` + sWhere + `
	),
	numbered AS (
		SELECT id, played_at, duration_sec,
		       SUM(COALESCE((played_at - prev_at) > INTERVAL '30 minutes', TRUE)::int)
		           OVER (ORDER BY played_at, id) AS sess
		FROM stream
	),
	sessions AS (
		SELECT sess,
		       COUNT(*) AS tracks,
		       EXTRACT(EPOCH FROM (MAX(played_at) - MIN(played_at))) AS span_sec,
		       COALESCE(SUM(duration_sec), 0) AS sum_sec
		FROM numbered
		GROUP BY sess
	)
	SELECT COUNT(*)::int,
	       COALESCE(AVG(tracks)::double precision, 0),
	       COALESCE(AVG(GREATEST(span_sec, sum_sec))::double precision, 0)
	FROM sessions`

	var sessionCount int
	var avgTracks, avgSec float64
	if err := q.QueryRow(ctx, sessSQL, sw.Args()...).Scan(&sessionCount, &avgTracks, &avgSec); err != nil {
		return HabitsResult{}, err
	}

	var ow db.WhereBuilder
	oWhere := scopeConds(&ow, scope)
	oLimit := ow.Arg(openerLimit)

	openerSQL := `WITH stream AS (
		SELECT listens.id, listens.played_at, listens.artist, listens.track_title,
		       LAG(listens.played_at) OVER (ORDER BY listens.played_at, listens.id) AS prev_at
		FROM listens
		WHERE ` + oWhere + `
	),
	numbered AS (
		SELECT artist, track_title,
		       COALESCE((played_at - prev_at) > INTERVAL '30 minutes', TRUE) AS is_start
		FROM stream
	)
	SELECT track_title, artist, COUNT(*) AS n
	FROM numbered
	WHERE is_start IS TRUE
	GROUP BY track_title, artist
	ORDER BY n DESC, track_title ASC, artist ASC
	LIMIT ` + oLimit

	oRows, err := q.Query(ctx, openerSQL, ow.Args()...)
	if err != nil {
		return HabitsResult{}, err
	}
	defer oRows.Close()

	topOpeners := []SessionOpener{}
	for oRows.Next() {
		var o SessionOpener
		if err := oRows.Scan(&o.Track, &o.Artist, &o.Count); err != nil {
			return HabitsResult{}, err
		}
		topOpeners = append(topOpeners, o)
	}
	if err := oRows.Err(); err != nil {
		return HabitsResult{}, err
	}

	var rw db.WhereBuilder
	rWhere := scopeConds(&rw, scope)
	rMin := rw.Arg(minRepeatStreak)
	rLimit := rw.Arg(repeatLimit)

	repeatSQL := `WITH stream AS (
		SELECT listens.id, listens.played_at, listens.artist, listens.track_title,
		       LAG(listens.played_at) OVER (ORDER BY listens.played_at, listens.id) AS prev_at,
		       LAG(listens.artist) OVER (ORDER BY listens.played_at, listens.id) AS prev_artist,
		       LAG(listens.track_title) OVER (ORDER BY listens.played_at, listens.id) AS prev_track
		FROM listens
		WHERE ` + rWhere + `
	),
	repeat_islands AS (
		SELECT artist, track_title, played_at,
		       SUM(COALESCE(
		           artist <> prev_artist
		           OR track_title <> prev_track
		           OR (played_at - prev_at) > INTERVAL '2 hours',
		           TRUE
		       )::int) OVER (ORDER BY played_at, id) AS island
		FROM stream
	)
	SELECT track_title, artist, COUNT(*) AS n, MIN(played_at) AS started_at
	FROM repeat_islands
	GROUP BY island, track_title, artist
	HAVING COUNT(*) >= ` + rMin + `
	ORDER BY n DESC, started_at DESC
	LIMIT ` + rLimit

	rRows, err := q.Query(ctx, repeatSQL, rw.Args()...)
	if err != nil {
		return HabitsResult{}, err
	}
	defer rRows.Close()

	repeatStreaks := []RepeatStreak{}
	for rRows.Next() {
		var r RepeatStreak
		var startedAt time.Time
		if err := rRows.Scan(&r.Track, &r.Artist, &r.Count, &startedAt); err != nil {
			return HabitsResult{}, err
		}
		r.StartedAt = ISOIn(startedAt, scope.TZ)
		repeatStreaks = append(repeatStreaks, r)
	}
	if err := rRows.Err(); err != nil {
		return HabitsResult{}, err
	}

	var dw db.WhereBuilder
	dTZ := dw.Arg(effectiveTZ(scope.TZ))
	dBounded := boundedConds(&dw, scope)
	dScope := scopeConds(&dw, scope)
	dLimit := dw.Arg(discoveryMonths)

	monthExpr := `date_trunc('month', timezone(` + dTZ + `, listens.played_at))`
	discSQL := `WITH first_artist_month AS (
		SELECT listens.artist, MIN(` + monthExpr + `) AS first_month
		FROM listens
		WHERE ` + dBounded + `
		GROUP BY listens.artist
	)
	SELECT ` + monthExpr + ` AS m,
	       COUNT(*) AS total,
	       COUNT(*) FILTER (WHERE ` + monthExpr + ` = first_artist_month.first_month) AS new_n
	FROM listens
	JOIN first_artist_month ON first_artist_month.artist = listens.artist
	WHERE ` + dScope + `
	GROUP BY m
	ORDER BY m DESC
	LIMIT ` + dLimit

	dRows, err := q.Query(ctx, discSQL, dw.Args()...)
	if err != nil {
		return HabitsResult{}, err
	}
	defer dRows.Close()

	descDiscovery := []MonthlyDiscovery{}
	for dRows.Next() {
		var m time.Time
		var total, newN int
		if err := dRows.Scan(&m, &total, &newN); err != nil {
			return HabitsResult{}, err
		}
		rate := 0.0
		if total > 0 {
			rate = math.Round((float64(newN)/float64(total))*10000) / 10000
		}
		descDiscovery = append(descDiscovery, MonthlyDiscovery{
			Month:        m.Format("2006-01"),
			NewListens:   newN,
			TotalListens: total,
			Rate:         rate,
		})
	}
	if err := dRows.Err(); err != nil {
		return HabitsResult{}, err
	}

	monthlyDiscovery := make([]MonthlyDiscovery, len(descDiscovery))
	for i := range descDiscovery {
		monthlyDiscovery[i] = descDiscovery[len(descDiscovery)-1-i]
	}

	return HabitsResult{
		SessionCount:      sessionCount,
		AvgSessionMinutes: math.Round((avgSec/60.0)*10) / 10,
		AvgSessionTracks:  math.Round(avgTracks*10) / 10,
		TopOpeners:        topOpeners,
		RepeatStreaks:     repeatStreaks,
		MonthlyDiscovery:  monthlyDiscovery,
	}, nil
}
