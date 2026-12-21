package ingest

import (
	"context"
	"errors"
	"log/slog"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/musicbrainz"
)

type ReleaseYearSource interface {
	ReleaseYear(ctx context.Context, releaseMBID string) (*int, error)
	TrackReleaseYear(ctx context.Context, trackMBID string) (*int, error)
}

type albumYearTarget struct {
	artist    string
	album     string
	albumMBID *string
	trackMBID *string
}

func FillMissingAlbumYears(
	ctx context.Context,
	q db.Querier,
	client ReleaseYearSource,
	maxAlbums *int,
) (int, error) {
	targets, err := albumsWithoutYear(ctx, q, maxAlbums)
	if err != nil {
		return 0, err
	}
	written := 0
	for _, t := range targets {
		var year *int
		var lookupErr error
		if t.albumMBID != nil && *t.albumMBID != "" {
			year, lookupErr = client.ReleaseYear(ctx, *t.albumMBID)
		}
		if lookupErr == nil && year == nil && t.trackMBID != nil && *t.trackMBID != "" {
			year, lookupErr = client.TrackReleaseYear(ctx, *t.trackMBID)
		}
		if lookupErr != nil {
			if ctx.Err() != nil {
				return written, ctx.Err()
			}
			if errors.Is(lookupErr, musicbrainz.MusicBrainzRateLimited) {
				slog.Warn("MusicBrainz is rate limiting, stopping this run")
				break
			}
			if errors.Is(lookupErr, musicbrainz.MusicBrainzBusy) {
				slog.Warn("MusicBrainz too busy, skipping album", "album", t.album, "artist", t.artist)
				continue
			}
			slog.Error("MusicBrainz lookup errored", "album", t.album, "artist", t.artist, "err", lookupErr)
			continue
		}
		_, err := q.Exec(ctx, `INSERT INTO album_years (artist, album, year)
VALUES ($1, $2, $3)
ON CONFLICT ON CONSTRAINT uq_album_year DO NOTHING`, t.artist, t.album, year)
		if err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

func albumsWithoutYear(ctx context.Context, q db.Querier, maxAlbums *int) ([]albumYearTarget, error) {
	var args []any
	query := `SELECT
	listens.artist,
	listens.album,
	COALESCE(
		mode() WITHIN GROUP (ORDER BY listens.album_mbid),
		MAX(album_art.mbid)
	),
	mode() WITHIN GROUP (ORDER BY listens.track_mbid)
FROM listens
LEFT OUTER JOIN album_art
	ON album_art.artist = listens.artist
   AND album_art.album = listens.album
WHERE listens.album IS NOT NULL
  AND (
      listens.album_mbid IS NOT NULL
      OR listens.track_mbid IS NOT NULL
      OR album_art.mbid IS NOT NULL
  )
  AND NOT EXISTS (
      SELECT album_years.id
      FROM album_years
      WHERE album_years.artist = listens.artist
        AND album_years.album = listens.album
  )
GROUP BY listens.artist, listens.album
ORDER BY COUNT(*) DESC, random()`
	if maxAlbums != nil {
		args = append(args, *maxAlbums)
		query += " LIMIT $1"
	}

	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []albumYearTarget
	for rows.Next() {
		var t albumYearTarget
		if err := rows.Scan(&t.artist, &t.album, &t.albumMBID, &t.trackMBID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
