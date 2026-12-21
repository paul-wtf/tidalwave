package ingest

import (
	"context"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

func FillMissingArtistTags(
	ctx context.Context,
	q db.Querier,
	sources []enrich.GenreSource,
	budgets map[string]int,
) (int, error) {
	written := 0
	for _, source := range sources {
		limit, hasLimit := budgets[source.Name()]
		artists, err := artistsWithoutGenres(ctx, q, source.Name(), limit, hasLimit)
		if err != nil {
			return written, err
		}
		err = enrich.AskEach(
			ctx,
			source.Name(),
			artists,
			source.ArtistGenres,
			func(ctx context.Context, artist string, genres []string) error {
				if genres == nil {
					genres = []string{}
				}
				if err := rememberArtistTags(ctx, q, artist, source.Name(), genres); err != nil {
					return err
				}
				written++
				return nil
			},
		)
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func artistsWithoutGenres(
	ctx context.Context,
	q db.Querier,
	source string,
	limit int,
	hasLimit bool,
) ([]string, error) {
	var w db.WhereBuilder
	sourceArg := w.Arg(source)
	w.Add("(artist_tags.id IS NULL OR (cardinality(artist_tags.tags) = 0 AND NOT (" + matching.WasAskedSQL("artist_tags.sources_asked", sourceArg) + ")))")
	query := `SELECT listens.artist
FROM listens
LEFT OUTER JOIN artist_tags
	ON artist_tags.artist = listens.artist
WHERE ` + w.SQL() + `
GROUP BY listens.artist
ORDER BY COUNT(*) DESC, random()`
	if hasLimit {
		query += " LIMIT " + w.Arg(limit)
	}

	rows, err := q.Query(ctx, query, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var artist string
		if err := rows.Scan(&artist); err != nil {
			return nil, err
		}
		out = append(out, artist)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func rememberArtistTags(ctx context.Context, q db.Querier, artist, source string, genres []string) error {
	query := `INSERT INTO artist_tags (artist, tags, sources_asked)
VALUES ($1, $2, ARRAY[$3]::text[])
ON CONFLICT ON CONSTRAINT uq_artist_tags DO UPDATE
SET tags = CASE WHEN cardinality(artist_tags.tags) > 0 THEN artist_tags.tags ELSE EXCLUDED.tags END,
    sources_asked = ` + matching.WithSourceSQL("artist_tags.sources_asked", "$3")
	_, err := q.Exec(ctx, query, artist, genres, source)
	return err
}
