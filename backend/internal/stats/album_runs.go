package stats

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

// Fallback when an album's track count is not yet known; known albums require 80% of tracks (min 3).
const (
	RunMinTracks = 6
	RunMaxGap    = 10 * time.Minute
)

type AlbumRun struct {
	Artist    string  `json:"artist"`
	Album     string  `json:"album"`
	StartedAt string  `json:"started_at"`
	Tracks    int     `json:"tracks"`
	Listens   int     `json:"listens"`
	Seconds   int     `json:"seconds"`
	ImageURL  *string `json:"image_url"`
}

type AlbumRunsResult struct {
	Total int        `json:"total"`
	Runs  []AlbumRun `json:"runs"`
}

func albumRunsCTE(w *db.WhereBuilder, scope Scope) string {
	where := scopeConds(w, scope)
	return fmt.Sprintf(`WITH stream AS (
		SELECT listens.id, listens.played_at, listens.artist, listens.album, listens.track_title,
		       listens.duration_sec,
		       LAG(listens.played_at) OVER (ORDER BY listens.played_at, listens.id) AS prev_at,
		       LAG(listens.duration_sec) OVER (ORDER BY listens.played_at, listens.id) AS prev_len,
		       LAG(listens.artist) OVER (ORDER BY listens.played_at, listens.id) AS prev_artist,
		       LAG(listens.album) OVER (ORDER BY listens.played_at, listens.id) AS prev_album
		FROM listens
		WHERE %s
	),
	numbered AS (
		SELECT id, played_at, artist, album, track_title, duration_sec,
		       SUM(COALESCE(
		           artist <> prev_artist
		           OR album IS DISTINCT FROM prev_album
		           OR (played_at - prev_at - COALESCE(prev_len, 0) * INTERVAL '1 second') > INTERVAL '10 minutes',
		           TRUE
		       )::int) OVER (ORDER BY played_at, id) AS run
		FROM stream
	),
	runs AS (
		SELECT numbered.artist, numbered.album,
		       MIN(numbered.played_at) AS started_at,
		       COUNT(DISTINCT numbered.track_title) AS tracks,
		       COUNT(*) AS listens,
		       COALESCE(SUM(numbered.duration_sec), 0) AS seconds,
		       album_art.image_url AS image_url
		FROM numbered
		LEFT OUTER JOIN album_art ON album_art.artist = numbered.artist AND album_art.album = numbered.album
		WHERE numbered.album IS NOT NULL
		GROUP BY numbered.run, numbered.artist, numbered.album, album_art.track_count, album_art.image_url
		HAVING COUNT(DISTINCT numbered.track_title) >= CASE
		    WHEN album_art.track_count IS NULL THEN %d
		    WHEN album_art.track_count < 3 THEN %d
		    ELSE GREATEST(3, CEIL(album_art.track_count * 0.8)::int)
		END
	)`, where, RunMinTracks, RunMinTracks)
}

func runsFilterSQL(w *db.WhereBuilder, artist, album *string) string {
	conds := []string{}
	if artist != nil {
		conds = append(conds, "runs.artist = "+w.Arg(*artist))
	}
	if album != nil {
		conds = append(conds, "runs.album = "+w.Arg(*album))
	}
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

func AlbumRuns(ctx context.Context, q db.Querier, scope Scope, limit int, artist, album *string) (AlbumRunsResult, error) {
	if limit <= 0 {
		limit = 20
	}

	var cw db.WhereBuilder
	countSQL := albumRunsCTE(&cw, scope) + ` SELECT COUNT(*) FROM runs` + runsFilterSQL(&cw, artist, album)
	var total int
	if err := q.QueryRow(ctx, countSQL, cw.Args()...).Scan(&total); err != nil {
		return AlbumRunsResult{}, err
	}

	var w db.WhereBuilder
	cte := albumRunsCTE(&w, scope)
	filter := runsFilterSQL(&w, artist, album)
	limitArg := w.Arg(limit)
	sql := cte + ` SELECT artist, album, started_at, tracks, listens, seconds, image_url FROM runs` + filter + ` ORDER BY started_at DESC LIMIT ` + limitArg

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return AlbumRunsResult{}, err
	}
	defer rows.Close()

	runs := []AlbumRun{}
	for rows.Next() {
		var r AlbumRun
		var startedAt time.Time
		if err := rows.Scan(&r.Artist, &r.Album, &startedAt, &r.Tracks, &r.Listens, &r.Seconds, &r.ImageURL); err != nil {
			return AlbumRunsResult{}, err
		}
		r.StartedAt = ISOIn(startedAt, scope.TZ)
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return AlbumRunsResult{}, err
	}

	return AlbumRunsResult{
		Total: total,
		Runs:  runs,
	}, nil
}
