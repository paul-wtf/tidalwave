package stats

import (
	"context"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

var LiveSources = []string{"lastfm", "scrobble"}

type SourceCount struct {
	Source  string `json:"source"`
	Listens int    `json:"listens"`
}

type SourceSummary struct {
	Imported           int           `json:"imported"`
	ImportedBeforeLive int           `json:"imported_before_live"`
	FirstLive          *string       `json:"first_live"`
	Sources            []SourceCount `json:"sources"`
}

func GetSourceSummary(ctx context.Context, q db.Querier, scope Scope) (SourceSummary, error) {
	var fw db.WhereBuilder
	ApplyBounded(&fw, scope)
	fw.Add("listens.source = ANY(?)", LiveSources)

	var firstLive *time.Time
	if err := q.QueryRow(ctx, `SELECT MIN(listens.played_at) FROM listens WHERE `+fw.SQL(), fw.Args()...).Scan(&firstLive); err != nil {
		return SourceSummary{}, err
	}

	var w db.WhereBuilder
	beforeExpr := "COUNT(*)"
	if firstLive != nil {
		beforeExpr = "COUNT(*) FILTER (WHERE listens.played_at < " + w.Arg(*firstLive) + ")"
	}
	ApplyScope(&w, scope)
	w.Add("NOT (listens.source = ANY(?))", LiveSources)

	sql := `SELECT listens.source, COUNT(*) AS cnt, ` + beforeExpr + `
		FROM listens
		WHERE ` + w.SQL() + `
		GROUP BY listens.source
		ORDER BY cnt DESC, listens.source ASC`

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return SourceSummary{}, err
	}
	defer rows.Close()

	res := SourceSummary{Sources: []SourceCount{}}
	if firstLive != nil {
		s := ISOIn(*firstLive, scope.TZ)
		res.FirstLive = &s
	}
	for rows.Next() {
		var src string
		var cnt, before int
		if err := rows.Scan(&src, &cnt, &before); err != nil {
			return SourceSummary{}, err
		}
		res.Imported += cnt
		res.ImportedBeforeLive += before
		res.Sources = append(res.Sources, SourceCount{Source: src, Listens: cnt})
	}
	return res, rows.Err()
}
