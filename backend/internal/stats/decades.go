package stats

import (
	"context"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type DecadeCount struct {
	Decade  int `json:"decade"`
	Listens int `json:"listens"`
}

type DecadesResult struct {
	Decades []DecadeCount `json:"decades"`
	Known   int           `json:"known"`
	Unknown int           `json:"unknown"`
	Pending int           `json:"pending"`
}

func Decades(ctx context.Context, q db.Querier, scope Scope) (DecadesResult, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)

	sql := `SELECT
		(album_years.year / 10 * 10) AS decade,
		COUNT(*) AS cnt,
		COUNT(*) FILTER (
			WHERE album_years.id IS NULL
			  AND listens.album IS NOT NULL
			  AND (listens.album_mbid IS NOT NULL OR listens.track_mbid IS NOT NULL OR album_art.mbid IS NOT NULL)
		) AS pending
	FROM listens
	LEFT OUTER JOIN album_years ON album_years.artist = listens.artist AND album_years.album = listens.album
	LEFT OUTER JOIN album_art ON album_art.artist = listens.artist AND album_art.album = listens.album
	WHERE ` + w.SQL() + `
	GROUP BY decade`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return DecadesResult{}, err
	}
	defer rows.Close()

	counts := map[int]int{}
	var known, unknown, pending int
	for rows.Next() {
		var d *int
		var cnt, pend int
		if err := rows.Scan(&d, &cnt, &pend); err != nil {
			return DecadesResult{}, err
		}
		if d == nil {
			unknown += cnt
		} else {
			counts[*d] = cnt
			known += cnt
		}
		pending += pend
	}
	if err := rows.Err(); err != nil {
		return DecadesResult{}, err
	}

	out := []DecadeCount{}
	if len(counts) > 0 {
		first := true
		var minD, maxD int
		for d := range counts {
			if first || d < minD {
				minD = d
			}
			if first || d > maxD {
				maxD = d
			}
			first = false
		}
		for d := minD; d <= maxD; d += 10 {
			out = append(out, DecadeCount{Decade: d, Listens: counts[d]})
		}
	}

	return DecadesResult{
		Decades: out,
		Known:   known,
		Unknown: unknown,
		Pending: pending,
	}, nil
}
