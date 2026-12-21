package ingest

import (
	"context"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
)

func FillMissingDurations(
	ctx context.Context,
	q db.Querier,
	sources []enrich.LengthSource,
	budgets map[string]int,
	userID *int,
) (int, error) {
	updated, err := ApplyKnownDurations(ctx, q, userID)
	if err != nil {
		return 0, err
	}
	for _, source := range sources {
		limit, hasLimit := budgets[source.Name()]
		wanted, err := unresolvedDurations(ctx, q, source.Name(), limit, hasLimit, userID)
		if err != nil {
			return updated, err
		}
		err = enrich.AskEach(
			ctx,
			source.Name(),
			wanted,
			source.TrackLength,
			func(ctx context.Context, item matching.Wanted, length *int) error {
				return rememberDuration(ctx, q, item, source.Name(), length)
			},
		)
		if err != nil {
			return updated, err
		}
		n, err := ApplyKnownDurations(ctx, q, userID)
		if err != nil {
			return updated, err
		}
		updated += n
	}
	return updated, nil
}

func ApplyKnownDurations(ctx context.Context, q db.Querier, userID *int) (int, error) {
	var w db.WhereBuilder
	w.Add("listens.duration_sec IS NULL")
	w.Add("track_durations.artist = listens.artist")
	w.Add("track_durations.track_title = listens.track_title")
	w.Add("track_durations.duration_sec IS NOT NULL")
	if userID != nil {
		w.Add("listens.user_id = ?", *userID)
	}
	query := `UPDATE listens
SET duration_sec = track_durations.duration_sec
FROM track_durations
WHERE ` + w.SQL()
	tag, err := q.Exec(ctx, query, w.Args()...)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func unresolvedDurations(
	ctx context.Context,
	q db.Querier,
	source string,
	limit int,
	hasLimit bool,
	userID *int,
) ([]matching.Wanted, error) {
	var w db.WhereBuilder
	sourceArg := w.Arg(source)
	w.Add("listens.duration_sec IS NULL")
	w.Add("(track_durations.id IS NULL OR (track_durations.duration_sec IS NULL AND NOT (" + matching.WasAskedSQL("track_durations.sources_asked", sourceArg) + ")))")
	if userID != nil {
		w.Add("listens.user_id = ?", *userID)
	}
	query := `SELECT
	listens.artist,
	listens.track_title,
	mode() WITHIN GROUP (ORDER BY listens.album),
	mode() WITHIN GROUP (ORDER BY listens.artist_raw)
FROM listens
LEFT OUTER JOIN track_durations
	ON track_durations.artist = listens.artist
   AND track_durations.track_title = listens.track_title
WHERE ` + w.SQL() + `
GROUP BY listens.artist, listens.track_title
ORDER BY COUNT(*) DESC, random()`
	if hasLimit {
		query += " LIMIT " + w.Arg(limit)
	}

	rows, err := q.Query(ctx, query, w.Args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []matching.Wanted
	for rows.Next() {
		var artist, title string
		var album, artistRaw *string
		if err := rows.Scan(&artist, &title, &album, &artistRaw); err != nil {
			return nil, err
		}
		out = append(out, matching.WantedFor(artist, artistRaw, title, album))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func rememberDuration(ctx context.Context, q db.Querier, item matching.Wanted, source string, length *int) error {
	query := `INSERT INTO track_durations (artist, track_title, duration_sec, sources_asked)
VALUES ($1, $2, $3, ARRAY[$4]::text[])
ON CONFLICT ON CONSTRAINT uq_track_duration DO UPDATE
SET duration_sec = COALESCE(track_durations.duration_sec, EXCLUDED.duration_sec),
    sources_asked = ` + matching.WithSourceSQL("track_durations.sources_asked", "$4")
	_, err := q.Exec(ctx, query, item.Artist, item.Title, length, source)
	return err
}
