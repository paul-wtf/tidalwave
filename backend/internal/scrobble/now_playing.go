package scrobble

import (
	"context"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/spellings"
)

const NowPlayingFallback = 10 * time.Minute

var nowFunc = func() time.Time { return time.Now().UTC() }

type NowPlaying struct {
	UserID    int
	Artist    string
	Track     string
	Album     *string
	StartedAt time.Time
	ExpiresAt time.Time
}

func canonical(ctx context.Context, q db.Querier, userID int, listen SubmittedListen) (string, string, *string, error) {
	aliases, err := spellings.AliasMap(ctx, q, userID)
	if err != nil {
		return "", "", nil, err
	}
	artist := listen.Artist
	if c, ok := aliases[artist]; ok {
		artist = c
	}

	var album *string
	if listen.Album != nil {
		albumAliases, err := spellings.AlbumAliasMap(ctx, q, userID)
		if err != nil {
			return "", "", nil, err
		}
		a := *listen.Album
		if c, ok := albumAliases[spellings.ScopedKey{Artist: artist, Name: a}]; ok {
			a = c
		}
		album = &a
	}

	trackAliases, err := spellings.TrackAliasMap(ctx, q, userID)
	if err != nil {
		return "", "", nil, err
	}
	track := listen.Track
	if c, ok := trackAliases[spellings.ScopedKey{Artist: artist, Name: track}]; ok {
		track = c
	}
	return artist, track, album, nil
}

func SetPlaying(ctx context.Context, q db.Querier, userID int, listen SubmittedListen) error {
	artist, track, album, err := canonical(ctx, q, userID, listen)
	if err != nil {
		return err
	}
	started := nowFunc()
	length := NowPlayingFallback
	if listen.DurationSec != nil && *listen.DurationSec != 0 {
		length = time.Duration(*listen.DurationSec) * time.Second
	}
	expires := started.Add(length)
	_, err = q.Exec(ctx, `
		INSERT INTO now_playing (user_id, artist, track, album, started_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id) DO UPDATE SET
			artist = EXCLUDED.artist,
			track = EXCLUDED.track,
			album = EXCLUDED.album,
			started_at = EXCLUDED.started_at,
			expires_at = EXCLUDED.expires_at`,
		userID, artist, track, album, started, expires,
	)
	return err
}

func ClearIfPlaying(ctx context.Context, q db.Querier, userID int, listens []SubmittedListen) error {
	var playingArtist, playingTrack string
	err := q.QueryRow(ctx, `
		SELECT artist, track
		FROM now_playing
		WHERE user_id = $1`,
		userID,
	).Scan(&playingArtist, &playingTrack)
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}

	for _, listen := range listens {
		artist, track, _, err := canonical(ctx, q, userID, listen)
		if err != nil {
			return err
		}
		if artist != playingArtist || track != playingTrack {
			continue
		}
		// Scrobblers send a play once it counts, often halfway through the track.
		if listen.ListenedAt != nil && listen.DurationSec != nil && *listen.DurationSec != 0 {
			ends := listen.ListenedAt.Add(time.Duration(*listen.DurationSec) * time.Second)
			if ends.After(nowFunc()) {
				_, err = q.Exec(ctx, `
					UPDATE now_playing
					SET expires_at = $1
					WHERE user_id = $2`,
					ends, userID,
				)
				return err
			}
		}
		_, err = q.Exec(ctx, `DELETE FROM now_playing WHERE user_id = $1`, userID)
		return err
	}
	return nil
}

func Current(ctx context.Context, q db.Querier, userID int) (*NowPlaying, error) {
	var np NowPlaying
	err := q.QueryRow(ctx, `
		SELECT user_id, artist, track, album, started_at, expires_at
		FROM now_playing
		WHERE user_id = $1 AND expires_at > $2`,
		userID, nowFunc(),
	).Scan(&np.UserID, &np.Artist, &np.Track, &np.Album, &np.StartedAt, &np.ExpiresAt)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &np, nil
}
