package stats

import (
	"context"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const (
	yearTop        = 10
	yearNewArtists = 10
	yearGenres     = 8
	yearRuns       = 6
)

type YearCount struct {
	Year    int `json:"year"`
	Listens int `json:"listens"`
}

type YearMonth struct {
	Month     int     `json:"month"`
	Listens   int     `json:"listens"`
	Seconds   int     `json:"seconds"`
	Artists   int     `json:"artists"`
	TopArtist *string `json:"top_artist"`
}

type YearBusiestDay struct {
	Date      string  `json:"date"`
	Listens   int     `json:"listens"`
	TopArtist *string `json:"top_artist"`
}

type YearListen struct {
	Track    string  `json:"track"`
	Artist   string  `json:"artist"`
	Album    *string `json:"album"`
	PlayedAt string  `json:"played_at"`
	ImageURL *string `json:"image_url"`
}

type YearNewArtists struct {
	Count int         `json:"count"`
	Top   []NewArtist `json:"top"`
}

type YearReview struct {
	Year          int             `json:"year"`
	Summary       Summary         `json:"summary"`
	Previous      *Summary        `json:"previous"`
	TopArtists    []ArtistCount   `json:"top_artists"`
	TopTracks     []TrackCount    `json:"top_tracks"`
	TopAlbums     []AlbumCount    `json:"top_albums"`
	Months        []YearMonth     `json:"months"`
	BusiestDay    *YearBusiestDay `json:"busiest_day"`
	FirstListen   *YearListen     `json:"first_listen"`
	LastListen    *YearListen     `json:"last_listen"`
	NewArtists    YearNewArtists  `json:"new_artists"`
	Genres        GenresResult    `json:"genres"`
	Decades       DecadesResult   `json:"decades"`
	LongestStreak *LongestStreak  `json:"longest_streak"`
	AlbumRuns     AlbumRunsResult `json:"album_runs"`
}

func YearBounds(year int, tz string) (time.Time, time.Time) {
	return LocalMidnight(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC), tz),
		LocalMidnight(time.Date(year+1, time.January, 1, 0, 0, 0, 0, time.UTC), tz)
}

func YearScope(scope Scope, year int) *Scope {
	since, until := YearBounds(year, scope.TZ)
	if scope.Floor != nil && scope.Floor.After(since) {
		return nil
	}
	if scope.Ceiling != nil && scope.Ceiling.Before(until) {
		return nil
	}
	cp := scope
	cp.Since = &since
	cp.Until = &until
	return &cp
}

func Years(ctx context.Context, q db.Querier, scope Scope) ([]YearCount, error) {
	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyBounded(&w, scope)

	yearExpr := `EXTRACT(year FROM timezone(` + tzArg + `, listens.played_at))::int`
	sql := `SELECT ` + yearExpr + ` AS y, COUNT(*) FROM listens WHERE ` + w.SQL() + ` GROUP BY y ORDER BY y DESC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []YearCount{}
	for rows.Next() {
		var y, n int
		if err := rows.Scan(&y, &n); err != nil {
			return nil, err
		}
		if YearScope(scope, y) != nil {
			out = append(out, YearCount{Year: y, Listens: n})
		}
	}
	return out, rows.Err()
}

type monthTotals struct {
	listens int
	seconds int
	artists int
}

func yearMonths(ctx context.Context, q db.Querier, scope Scope, sortBy SortBy) ([]YearMonth, error) {
	var tw db.WhereBuilder
	tTZ := tw.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&tw, scope)

	mExpr := `EXTRACT(month FROM timezone(` + tTZ + `, listens.played_at))::int`
	totalsSQL := `SELECT ` + mExpr + ` AS m, COUNT(*), COALESCE(SUM(listens.duration_sec), 0), COUNT(DISTINCT listens.artist)
		FROM listens
		WHERE ` + tw.SQL() + `
		GROUP BY m`

	tRows, err := q.Query(ctx, totalsSQL, tw.Args()...)
	if err != nil {
		return nil, err
	}
	defer tRows.Close()

	totals := map[int]monthTotals{}
	for tRows.Next() {
		var m int
		var t monthTotals
		if err := tRows.Scan(&m, &t.listens, &t.seconds, &t.artists); err != nil {
			return nil, err
		}
		totals[m] = t
	}
	if err := tRows.Err(); err != nil {
		return nil, err
	}

	var aw db.WhereBuilder
	aTZ := aw.Arg(effectiveTZ(scope.TZ))
	aWhere := scopeConds(&aw, scope)

	amExpr := `EXTRACT(month FROM timezone(` + aTZ + `, listens.played_at))::int`
	artistOrder := "n DESC, artist ASC"
	if sortBy == SortTime {
		artistOrder = "sec DESC, n DESC, artist ASC"
	}
	topSQL := `WITH per_artist AS (
		SELECT ` + amExpr + ` AS m, listens.artist, COUNT(*) AS n, COALESCE(SUM(listens.duration_sec), 0) AS sec
		FROM listens
		WHERE ` + aWhere + `
		GROUP BY m, listens.artist
	),
	ranked AS (
		SELECT m, artist, ROW_NUMBER() OVER (PARTITION BY m ORDER BY ` + artistOrder + `) AS rn
		FROM per_artist
	)
	SELECT m, artist FROM ranked WHERE rn = 1`

	aRows, err := q.Query(ctx, topSQL, aw.Args()...)
	if err != nil {
		return nil, err
	}
	defer aRows.Close()

	tops := map[int]string{}
	for aRows.Next() {
		var m int
		var artist string
		if err := aRows.Scan(&m, &artist); err != nil {
			return nil, err
		}
		tops[m] = artist
	}
	if err := aRows.Err(); err != nil {
		return nil, err
	}

	out := make([]YearMonth, 12)
	for m := 1; m <= 12; m++ {
		t := totals[m]
		var top *string
		if artist, ok := tops[m]; ok {
			a := artist
			top = &a
		}
		out[m-1] = YearMonth{
			Month:     m,
			Listens:   t.listens,
			Seconds:   t.seconds,
			Artists:   t.artists,
			TopArtist: top,
		}
	}
	return out, nil
}

func yearBusiestDay(ctx context.Context, q db.Querier, scope Scope) (*YearBusiestDay, error) {
	b, err := busiestDay(ctx, q, scope)
	if err != nil || b == nil {
		return nil, err
	}

	dayDate, err := time.Parse("2006-01-02", b.Date)
	if err != nil {
		return nil, err
	}

	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)
	dayArg := w.Arg(dayDate)

	sql := `SELECT listens.artist
		FROM listens
		WHERE ` + w.SQL() + ` AND (timezone(` + tzArg + `, listens.played_at))::date = ` + dayArg + `
		GROUP BY listens.artist
		ORDER BY COUNT(*) DESC, listens.artist ASC
		LIMIT 1`

	var top *string
	err = q.QueryRow(ctx, sql, w.Args()...).Scan(&top)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}

	return &YearBusiestDay{
		Date:      b.Date,
		Listens:   b.Listens,
		TopArtist: top,
	}, nil
}

func edgeListen(ctx context.Context, q db.Querier, scope Scope, last bool) (*YearListen, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)

	orderBy := "listens.played_at ASC, listens.id ASC"
	if last {
		orderBy = "listens.played_at DESC, listens.id DESC"
	}

	sql := `SELECT listens.track_title, listens.artist, listens.album, listens.played_at, album_art.image_url
		FROM listens
		LEFT OUTER JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
		WHERE ` + w.SQL() + `
		ORDER BY ` + orderBy + `
		LIMIT 1`

	var item YearListen
	var playedAt time.Time
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(&item.Track, &item.Artist, &item.Album, &playedAt, &item.ImageURL)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.PlayedAt = ISOIn(playedAt, scope.TZ)
	return &item, nil
}

func yearNewArtistsSummary(ctx context.Context, q db.Querier, scope Scope) (YearNewArtists, error) {
	var cw db.WhereBuilder
	boundedWhere := boundedConds(&cw, scope)
	rangeWhere := inRangeConds(&cw, "first_seen.first", scope)

	countSQL := `WITH first_seen AS (
		SELECT listens.artist, MIN(listens.played_at) AS first
		FROM listens
		WHERE ` + boundedWhere + `
		GROUP BY listens.artist
	)
	SELECT COUNT(*) FROM first_seen WHERE ` + rangeWhere

	var count int
	if err := q.QueryRow(ctx, countSQL, cw.Args()...).Scan(&count); err != nil {
		return YearNewArtists{}, err
	}
	top, err := newArtists(ctx, q, scope, yearNewArtists)
	if err != nil {
		return YearNewArtists{}, err
	}
	return YearNewArtists{Count: count, Top: top}, nil
}

func YearInReview(ctx context.Context, q db.Querier, scope Scope, year int, compare bool, sortBy SortBy) (YearReview, error) {
	if sortBy == "" {
		sortBy = SortListens
	}

	var previous *Summary
	if compare {
		since, until := YearBounds(year-1, scope.TZ)
		prevScope := scope
		prevScope.Since = &since
		prevScope.Until = &until
		p, err := SummaryStats(ctx, q, prevScope)
		if err != nil {
			return YearReview{}, err
		}
		previous = &p
	}

	summary, err := SummaryStats(ctx, q, scope)
	if err != nil {
		return YearReview{}, err
	}
	topArtists, err := TopArtists(ctx, q, scope, yearTop, nil, sortBy)
	if err != nil {
		return YearReview{}, err
	}
	topTracks, err := TopTracks(ctx, q, scope, yearTop, nil, nil, nil, sortBy)
	if err != nil {
		return YearReview{}, err
	}
	topAlbums, err := TopAlbums(ctx, q, scope, yearTop, nil, nil, nil, sortBy)
	if err != nil {
		return YearReview{}, err
	}
	months, err := yearMonths(ctx, q, scope, sortBy)
	if err != nil {
		return YearReview{}, err
	}
	busiest, err := yearBusiestDay(ctx, q, scope)
	if err != nil {
		return YearReview{}, err
	}
	firstListen, err := edgeListen(ctx, q, scope, false)
	if err != nil {
		return YearReview{}, err
	}
	lastListen, err := edgeListen(ctx, q, scope, true)
	if err != nil {
		return YearReview{}, err
	}
	newArt, err := yearNewArtistsSummary(ctx, q, scope)
	if err != nil {
		return YearReview{}, err
	}
	genreRes, err := Genres(ctx, q, scope, yearGenres, sortBy)
	if err != nil {
		return YearReview{}, err
	}
	decadeRes, err := Decades(ctx, q, scope)
	if err != nil {
		return YearReview{}, err
	}
	streak, err := longestStreak(ctx, q, scope)
	if err != nil {
		return YearReview{}, err
	}
	runs, err := AlbumRuns(ctx, q, scope, yearRuns, nil, nil)
	if err != nil {
		return YearReview{}, err
	}

	return YearReview{
		Year:          year,
		Summary:       summary,
		Previous:      previous,
		TopArtists:    topArtists,
		TopTracks:     topTracks,
		TopAlbums:     topAlbums,
		Months:        months,
		BusiestDay:    busiest,
		FirstListen:   firstListen,
		LastListen:    lastListen,
		NewArtists:    newArt,
		Genres:        genreRes,
		Decades:       decadeRes,
		LongestStreak: streak,
		AlbumRuns:     runs,
	}, nil
}
