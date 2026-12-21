package ingest

import (
	"context"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

type albumTarget struct {
	artist    string
	artistRaw *string
	album     string
}

func FillMissingCovers(
	ctx context.Context,
	q db.Querier,
	sources []enrich.CoverSource,
	budgets map[string]int,
) (int, error) {
	written := 0
	for _, source := range sources {
		limit, hasLimit := budgets[source.Name()]
		albums, err := albumsWithoutCover(ctx, q, source.Name(), limit, hasLimit)
		if err != nil {
			return written, err
		}
		err = enrich.AskEach(
			ctx,
			source.Name(),
			albums,
			func(ctx context.Context, item albumTarget) (*matching.AlbumInfo, error) {
				return source.AlbumCover(ctx, item.artist, item.artistRaw, item.album)
			},
			func(ctx context.Context, item albumTarget, info *matching.AlbumInfo) error {
				var value matching.AlbumInfo
				if info != nil {
					value = *info
				}
				if err := rememberCover(ctx, q, item, source.Name(), value); err != nil {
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

func albumsWithoutCover(
	ctx context.Context,
	q db.Querier,
	source string,
	limit int,
	hasLimit bool,
) ([]albumTarget, error) {
	var w db.WhereBuilder
	sourceArg := w.Arg(source)
	w.Add("listens.album IS NOT NULL")
	w.Add("(album_art.id IS NULL OR (album_art.image_url IS NULL AND NOT (" + matching.WasAskedSQL("album_art.sources_asked", sourceArg) + ")))")
	query := `SELECT
	listens.artist,
	mode() WITHIN GROUP (ORDER BY listens.artist_raw),
	listens.album
FROM listens
LEFT OUTER JOIN album_art
	ON album_art.artist = listens.artist
   AND album_art.album = listens.album
WHERE ` + w.SQL() + `
GROUP BY listens.artist, listens.album
ORDER BY COUNT(*) DESC, random()`
	if hasLimit {
		query += " LIMIT " + w.Arg(limit)
	}

	rows, err := q.Query(ctx, query, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []albumTarget
	for rows.Next() {
		var t albumTarget
		if err := rows.Scan(&t.artist, &t.artistRaw, &t.album); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func rememberCover(ctx context.Context, q db.Querier, item albumTarget, source string, info matching.AlbumInfo) error {
	query := `INSERT INTO album_art (artist, album, image_url, mbid, track_count, sources_asked)
VALUES ($1, $2, $3, $4, $5, ARRAY[$6]::text[])
ON CONFLICT ON CONSTRAINT uq_album_art DO UPDATE
SET image_url = COALESCE(album_art.image_url, EXCLUDED.image_url),
    mbid = COALESCE(album_art.mbid, EXCLUDED.mbid),
    track_count = COALESCE(album_art.track_count, EXCLUDED.track_count),
    sources_asked = ` + matching.WithSourceSQL("album_art.sources_asked", "$6")
	_, err := q.Exec(ctx, query, item.artist, item.album, info.ImageURL, info.MBID, info.TrackCount, source)
	return err
}
