package stats

import (
	"context"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type SortBy string

const (
	SortListens SortBy = "listens"
	SortTime    SortBy = "time"
)

type Summary struct {
	TotalListens           int `json:"total_listens"`
	DistinctArtists        int `json:"distinct_artists"`
	DistinctTracks         int `json:"distinct_tracks"`
	DistinctAlbums         int `json:"distinct_albums"`
	TotalSeconds           int `json:"total_seconds"`
	UnknownDurationListens int `json:"unknown_duration_listens"`
}

type ArtistCount struct {
	Artist   string  `json:"artist"`
	Count    int     `json:"count"`
	Seconds  int     `json:"seconds"`
	ImageURL *string `json:"image_url"`
}

type TrackCount struct {
	Track    string  `json:"track"`
	Artist   string  `json:"artist"`
	Count    int     `json:"count"`
	Seconds  int     `json:"seconds"`
	ImageURL *string `json:"image_url"`
}

type AlbumCount struct {
	Album    *string `json:"album"`
	Artist   string  `json:"artist"`
	Count    int     `json:"count"`
	Seconds  int     `json:"seconds"`
	ImageURL *string `json:"image_url"`
}

type MetricPoint struct {
	Period  string `json:"period"`
	Listens int    `json:"listens"`
	Artists int    `json:"artists"`
	Albums  int    `json:"albums"`
	Seconds int    `json:"seconds"`
}

type HistoryPoint struct {
	Period string `json:"period"`
	Count  int    `json:"count"`
}

type RecentItem struct {
	ID          int     `json:"id"`
	Track       string  `json:"track"`
	Artist      string  `json:"artist"`
	Album       *string `json:"album"`
	PlayedAt    string  `json:"played_at"`
	DurationSec *int    `json:"duration_sec"`
	Source      string  `json:"source"`
	ImageURL    *string `json:"image_url"`
}

type RecentFilter struct {
	Limit          int
	Artist         *string
	Album          *string
	Track          *string
	BeforePlayedAt *time.Time
	BeforeID       *int
	Source         *string
	Query          *string
}

func TopArtists(ctx context.Context, q db.Querier, scope Scope, limit int, genre *string, sort SortBy) ([]ArtistCount, error) {
	var w db.WhereBuilder
	coverSQL := ArtistCoverSubquery(&w, scope, nil)
	ApplyScope(&w, scope)
	ApplyEntity(&w, nil, nil, nil, genre)
	limitArg := w.Arg(limit)

	orderBy := "count DESC, listens.artist ASC"
	if sort == SortTime {
		orderBy = "seconds DESC, count DESC, listens.artist ASC"
	}

	sql := `SELECT listens.artist, COUNT(*) AS count, COALESCE(SUM(listens.duration_sec), 0) AS seconds, cover.image_url
		FROM listens
		LEFT OUTER JOIN (` + coverSQL + `) AS cover ON cover.artist = listens.artist
		WHERE ` + w.SQL() + `
		GROUP BY listens.artist, cover.image_url
		ORDER BY ` + orderBy + `
		LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ArtistCount{}
	for rows.Next() {
		var r ArtistCount
		if err := rows.Scan(&r.Artist, &r.Count, &r.Seconds, &r.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func TopTracks(ctx context.Context, q db.Querier, scope Scope, limit int, artist, album, track *string, sort SortBy) ([]TrackCount, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	ApplyEntity(&w, artist, album, track, nil)
	limitArg := w.Arg(limit)

	orderBy := "count DESC, track_title ASC, artist ASC"
	if sort == SortTime {
		orderBy = "seconds DESC, count DESC, track_title ASC, artist ASC"
	}

	// Covers are looked up after the limit; the subquery's own listens shadows the outer one, so the scope applies to it as written.
	sql := `WITH top AS (
			SELECT listens.track_title, listens.artist, COUNT(*) AS count, COALESCE(SUM(listens.duration_sec), 0) AS seconds
			FROM listens
			WHERE ` + w.SQL() + `
			GROUP BY listens.artist, listens.track_title
			ORDER BY ` + orderBy + `
			LIMIT ` + limitArg + `
		)
		SELECT track_title, artist, count, seconds, (
			SELECT album_art.image_url
			FROM listens
			JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
			WHERE ` + w.SQL() + `
				AND listens.artist = top.artist AND listens.track_title = top.track_title
				AND album_art.image_url IS NOT NULL
			GROUP BY listens.album, album_art.image_url
			ORDER BY COUNT(*) DESC, listens.album ASC
			LIMIT 1
		)
		FROM top
		ORDER BY ` + orderBy

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TrackCount{}
	for rows.Next() {
		var r TrackCount
		if err := rows.Scan(&r.Track, &r.Artist, &r.Count, &r.Seconds, &r.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func TopAlbums(ctx context.Context, q db.Querier, scope Scope, limit int, artist, album, track *string, sort SortBy) ([]AlbumCount, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	ApplyEntity(&w, artist, album, track, nil)
	limitArg := w.Arg(limit)

	orderBy := "count DESC, listens.album ASC, listens.artist ASC"
	if sort == SortTime {
		orderBy = "seconds DESC, count DESC, listens.album ASC, listens.artist ASC"
	}

	sql := `SELECT listens.album, listens.artist, COUNT(*) AS count, COALESCE(SUM(listens.duration_sec), 0) AS seconds, album_art.image_url
		FROM listens
		LEFT OUTER JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
		WHERE ` + w.SQL() + `
		GROUP BY listens.album, listens.artist, album_art.image_url
		ORDER BY ` + orderBy + `
		LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AlbumCount{}
	for rows.Next() {
		var r AlbumCount
		if err := rows.Scan(&r.Album, &r.Artist, &r.Count, &r.Seconds, &r.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func TotalListens(ctx context.Context, q db.Querier, scope Scope) (int, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	var count int
	err := q.QueryRow(ctx, `SELECT COUNT(*) FROM listens WHERE `+w.SQL(), w.Args()...).Scan(&count)
	return count, err
}

func SummaryStats(ctx context.Context, q db.Querier, scope Scope) (Summary, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	sql := `SELECT
		COUNT(*),
		COUNT(DISTINCT listens.artist),
		COUNT(DISTINCT (listens.artist, listens.track_title)),
		COUNT(DISTINCT (listens.artist, listens.album)) FILTER (WHERE listens.album IS NOT NULL),
		COALESCE(SUM(listens.duration_sec), 0),
		COUNT(*) FILTER (WHERE listens.duration_sec IS NULL)
	FROM listens
	WHERE ` + w.SQL()

	var s Summary
	err := q.QueryRow(ctx, sql, w.Args()...).Scan(
		&s.TotalListens,
		&s.DistinctArtists,
		&s.DistinctTracks,
		&s.DistinctAlbums,
		&s.TotalSeconds,
		&s.UnknownDurationListens,
	)
	return s, err
}

func MetricsOverTime(ctx context.Context, q db.Querier, scope Scope, bucket string, artist, album, track, genre *string) ([]MetricPoint, error) {
	var w db.WhereBuilder
	bucketArg := w.Arg(bucket)
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)
	ApplyEntity(&w, artist, album, track, genre)

	periodExpr := `date_trunc(` + bucketArg + `, timezone(` + tzArg + `, listens.played_at))`
	sql := `SELECT
		` + periodExpr + ` AS period,
		COUNT(*) AS listens,
		COUNT(DISTINCT listens.artist) AS artists,
		COUNT(DISTINCT (listens.artist, listens.album)) FILTER (WHERE listens.album IS NOT NULL) AS albums,
		COALESCE(SUM(listens.duration_sec), 0) AS seconds
	FROM listens
	WHERE ` + w.SQL() + `
	GROUP BY period
	ORDER BY period ASC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MetricPoint{}
	for rows.Next() {
		var period time.Time
		var p MetricPoint
		if err := rows.Scan(&period, &p.Listens, &p.Artists, &p.Albums, &p.Seconds); err != nil {
			return nil, err
		}
		p.Period = NaiveISO(period)
		out = append(out, p)
	}
	return out, rows.Err()
}

func ListeningClock(ctx context.Context, q db.Querier, scope Scope, artist, album, track *string) ([]int, error) {
	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)
	ApplyEntity(&w, artist, album, track, nil)

	hourExpr := `EXTRACT(hour FROM timezone(` + tzArg + `, listens.played_at))::int`
	sql := `SELECT ` + hourExpr + ` AS h, COUNT(*) FROM listens WHERE ` + w.SQL() + ` GROUP BY h`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]int, 24)
	for rows.Next() {
		var h, c int
		if err := rows.Scan(&h, &c); err != nil {
			return nil, err
		}
		if h >= 0 && h < 24 {
			out[h] = c
		}
	}
	return out, rows.Err()
}

func ListeningWeekday(ctx context.Context, q db.Querier, scope Scope, artist, album, track *string) ([]int, error) {
	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)
	ApplyEntity(&w, artist, album, track, nil)

	dowExpr := `EXTRACT(isodow FROM timezone(` + tzArg + `, listens.played_at))::int`
	sql := `SELECT ` + dowExpr + ` AS d, COUNT(*) FROM listens WHERE ` + w.SQL() + ` GROUP BY d`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]int, 7)
	for rows.Next() {
		var d, c int
		if err := rows.Scan(&d, &c); err != nil {
			return nil, err
		}
		if d >= 1 && d <= 7 {
			out[d-1] = c
		}
	}
	return out, rows.Err()
}

func ListeningHourWeekday(ctx context.Context, q db.Querier, scope Scope) ([][]int, error) {
	var w db.WhereBuilder
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)

	dowExpr := `EXTRACT(isodow FROM timezone(` + tzArg + `, listens.played_at))::int`
	hourExpr := `EXTRACT(hour FROM timezone(` + tzArg + `, listens.played_at))::int`
	sql := `SELECT ` + dowExpr + ` AS d, ` + hourExpr + ` AS h, COUNT(*) FROM listens WHERE ` + w.SQL() + ` GROUP BY d, h`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	grid := make([][]int, 7)
	for i := range grid {
		grid[i] = make([]int, 24)
	}
	for rows.Next() {
		var d, h, c int
		if err := rows.Scan(&d, &h, &c); err != nil {
			return nil, err
		}
		if d >= 1 && d <= 7 && h >= 0 && h < 24 {
			grid[d-1][h] = c
		}
	}
	return grid, rows.Err()
}

func ListensOverTime(ctx context.Context, q db.Querier, scope Scope, bucket string) ([]HistoryPoint, error) {
	var w db.WhereBuilder
	bucketArg := w.Arg(bucket)
	tzArg := w.Arg(effectiveTZ(scope.TZ))
	ApplyScope(&w, scope)

	periodExpr := `date_trunc(` + bucketArg + `, timezone(` + tzArg + `, listens.played_at))`
	sql := `SELECT ` + periodExpr + ` AS period, COUNT(*) FROM listens WHERE ` + w.SQL() + ` GROUP BY period ORDER BY period ASC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []HistoryPoint{}
	for rows.Next() {
		var period time.Time
		var count int
		if err := rows.Scan(&period, &count); err != nil {
			return nil, err
		}
		out = append(out, HistoryPoint{Period: NaiveISO(period), Count: count})
	}
	return out, rows.Err()
}

func RecentListens(ctx context.Context, q db.Querier, scope Scope, f RecentFilter) ([]RecentItem, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	ApplyEntity(&w, f.Artist, f.Album, f.Track, nil)
	if f.BeforePlayedAt != nil {
		cutoff := f.BeforePlayedAt.UTC()
		if f.BeforeID != nil {
			w.Add("(listens.played_at, listens.id) < (?, ?)", cutoff, *f.BeforeID)
		} else {
			w.Add("listens.played_at < ?", cutoff)
		}
	}
	if f.Source != nil {
		w.Add("listens.source = ?", *f.Source)
	}
	if f.Query != nil {
		if needle := strings.TrimSpace(*f.Query); needle != "" {
			p := w.Arg("%" + EscapeLike(needle) + "%")
			w.Add(`(listens.track_title ILIKE ` + p + ` ESCAPE '\' OR listens.artist ILIKE ` + p + ` ESCAPE '\' OR listens.album ILIKE ` + p + ` ESCAPE '\')`)
		}
	}
	limitArg := w.Arg(limit)

	sql := `SELECT
		listens.id,
		listens.track_title,
		listens.artist,
		listens.album,
		listens.played_at,
		listens.duration_sec,
		listens.source,
		album_art.image_url
	FROM listens
	LEFT OUTER JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
	WHERE ` + w.SQL() + `
	ORDER BY listens.played_at DESC, listens.id DESC
	LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []RecentItem{}
	for rows.Next() {
		var item RecentItem
		var playedAt time.Time
		if err := rows.Scan(
			&item.ID,
			&item.Track,
			&item.Artist,
			&item.Album,
			&playedAt,
			&item.DurationSec,
			&item.Source,
			&item.ImageURL,
		); err != nil {
			return nil, err
		}
		item.PlayedAt = ISOIn(playedAt, scope.TZ)
		out = append(out, item)
	}
	return out, rows.Err()
}
