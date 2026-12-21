package stats

import (
	"context"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/scrobble"
)

type NowPlayingResult struct {
	Track    string  `json:"track"`
	Artist   string  `json:"artist"`
	Album    *string `json:"album"`
	ImageURL *string `json:"image_url"`
}

func NowPlaying(ctx context.Context, q db.Querier, userID int) (*NowPlayingResult, error) {
	reported, err := scrobble.Current(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if reported == nil {
		return nil, nil
	}

	var imageURL *string
	if reported.Album != nil {
		err := q.QueryRow(ctx,
			`SELECT image_url FROM album_art WHERE artist = $1 AND album = $2`,
			reported.Artist, *reported.Album,
		).Scan(&imageURL)
		if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
	}

	return &NowPlayingResult{
		Track:    reported.Track,
		Artist:   reported.Artist,
		Album:    reported.Album,
		ImageURL: imageURL,
	}, nil
}
