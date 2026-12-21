package stats

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type GenreCount struct {
	Genre   string `json:"genre"`
	Listens int    `json:"listens"`
	Seconds int    `json:"seconds"`
	Artists int    `json:"artists"`
}

type GenresResult struct {
	Genres        []GenreCount `json:"genres"`
	Artists       int          `json:"artists"`
	TaggedArtists int          `json:"tagged_artists"`
}

type GenreDetail struct {
	Genre                  string `json:"genre"`
	Listens                int    `json:"listens"`
	Seconds                int    `json:"seconds"`
	Artists                int    `json:"artists"`
	UnknownDurationListens int    `json:"unknown_duration_listens"`
}

func Genres(ctx context.Context, q db.Querier, scope Scope, limit int, sort SortBy) (GenresResult, error) {
	var w db.WhereBuilder
	ApplyScope(&w, scope)
	limitArg := w.Arg(limit)

	orderBy := "listens DESC, tagged.genre ASC"
	if sort == SortTime {
		orderBy = "seconds DESC, listens DESC, tagged.genre ASC"
	}

	sql := fmt.Sprintf(`WITH per_artist AS (
		SELECT listens.artist, COUNT(*) AS n, COALESCE(SUM(listens.duration_sec), 0) AS sec
		FROM listens
		WHERE %s
		GROUP BY listens.artist
	),
	tagged AS (
		SELECT per_artist.n, per_artist.sec, UNNEST(artist_tags.tags[1:%d]) AS genre
		FROM per_artist
		JOIN artist_tags ON artist_tags.artist = per_artist.artist
	)
	SELECT tagged.genre, SUM(tagged.n) AS listens, SUM(tagged.sec) AS seconds, COUNT(*) AS artists
	FROM tagged
	GROUP BY tagged.genre
	ORDER BY %s
	LIMIT %s`, w.SQL(), GenreTags, orderBy, limitArg)

	rows, err := q.Query(ctx, sql, w.Args()...)
	if err != nil {
		return GenresResult{}, err
	}
	defer rows.Close()

	list := []GenreCount{}
	for rows.Next() {
		var g GenreCount
		if err := rows.Scan(&g.Genre, &g.Listens, &g.Seconds, &g.Artists); err != nil {
			return GenresResult{}, err
		}
		list = append(list, g)
	}
	if err := rows.Err(); err != nil {
		return GenresResult{}, err
	}

	var cw db.WhereBuilder
	ApplyScope(&cw, scope)
	countSQL := `SELECT COUNT(*), COUNT(artist_tags.id)
		FROM (
			SELECT listens.artist
			FROM listens
			WHERE ` + cw.SQL() + `
			GROUP BY listens.artist
		) AS per_artist
		LEFT OUTER JOIN artist_tags ON artist_tags.artist = per_artist.artist`

	var artists, taggedArtists int
	if err := q.QueryRow(ctx, countSQL, cw.Args()...).Scan(&artists, &taggedArtists); err != nil {
		return GenresResult{}, err
	}

	return GenresResult{
		Genres:        list,
		Artists:       artists,
		TaggedArtists: taggedArtists,
	}, nil
}

func GetGenreDetail(ctx context.Context, q db.Querier, scope Scope, genre string) (*GenreDetail, error) {
	g := strings.ToLower(strings.TrimSpace(genre))

	var kw db.WhereBuilder
	ApplyBounded(&kw, scope)
	ApplyEntity(&kw, nil, nil, nil, &g)
	var id int
	err := q.QueryRow(ctx, `SELECT listens.id FROM listens WHERE `+kw.SQL()+` LIMIT 1`, kw.Args()...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var w db.WhereBuilder
	ApplyScope(&w, scope)
	ApplyEntity(&w, nil, nil, nil, &g)
	sql := `SELECT
		COUNT(*),
		COALESCE(SUM(listens.duration_sec), 0),
		COUNT(DISTINCT listens.artist),
		COUNT(*) FILTER (WHERE listens.duration_sec IS NULL)
	FROM listens
	WHERE ` + w.SQL()

	d := GenreDetail{Genre: g}
	if err := q.QueryRow(ctx, sql, w.Args()...).Scan(&d.Listens, &d.Seconds, &d.Artists, &d.UnknownDurationListens); err != nil {
		return nil, err
	}
	return &d, nil
}
