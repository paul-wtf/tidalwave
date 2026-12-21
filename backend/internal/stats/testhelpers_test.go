package stats

import (
	"context"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type listenSeed struct {
	artist      string
	trackTitle  string
	album       *string
	playedAt    time.Time
	durationSec *int
	source      string
	loved       bool
	albumMBID   *string
	trackMBID   *string
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }
func timePtr(t time.Time) *time.Time {
	return &t
}

func utc(y int, m time.Month, d, hh, mm, ss int) time.Time {
	return time.Date(y, m, d, hh, mm, ss, 0, time.UTC)
}

func addUser(t *testing.T, ctx context.Context, q db.Querier, username string) int {
	t.Helper()
	var id int
	if err := q.QueryRow(ctx, `INSERT INTO users (username) VALUES ($1) RETURNING id`, username).Scan(&id); err != nil {
		t.Fatalf("insert user %q: %v", username, err)
	}
	return id
}

func insertListens(t *testing.T, ctx context.Context, q db.Querier, userID int, rows []listenSeed) {
	t.Helper()
	for _, r := range rows {
		src := r.source
		if src == "" {
			src = "lastfm"
		}
		_, err := q.Exec(ctx, `
			INSERT INTO listens (
				user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw,
				played_at, duration_sec, source, loved, album_mbid, track_mbid
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT ON CONSTRAINT uq_listen_dedup DO NOTHING`,
			userID, r.trackTitle, r.trackTitle, r.artist, r.artist, r.album, r.album,
			r.playedAt, r.durationSec, src, r.loved, r.albumMBID, r.trackMBID,
		)
		if err != nil {
			t.Fatalf("insert listen: %v", err)
		}
	}
}

func insertAlbumArt(t *testing.T, ctx context.Context, q db.Querier, artist, album string, imageURL, mbid *string, trackCount *int) {
	t.Helper()
	_, err := q.Exec(ctx, `
		INSERT INTO album_art (artist, album, image_url, mbid, track_count)
		VALUES ($1, $2, $3, $4, $5)`,
		artist, album, imageURL, mbid, trackCount,
	)
	if err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
}

func insertArtistTags(t *testing.T, ctx context.Context, q db.Querier, artist string, tags []string) {
	t.Helper()
	_, err := q.Exec(ctx, `INSERT INTO artist_tags (artist, tags) VALUES ($1, $2)`, artist, tags)
	if err != nil {
		t.Fatalf("insert artist_tags: %v", err)
	}
}

func insertAlbumYear(t *testing.T, ctx context.Context, q db.Querier, artist, album string, year *int) {
	t.Helper()
	_, err := q.Exec(ctx, `INSERT INTO album_years (artist, album, year) VALUES ($1, $2, $3)`, artist, album, year)
	if err != nil {
		t.Fatalf("insert album_years: %v", err)
	}
}

func insertTrackDuration(t *testing.T, ctx context.Context, q db.Querier, artist, track string, durationSec *int) {
	t.Helper()
	_, err := q.Exec(ctx, `INSERT INTO track_durations (artist, track_title, duration_sec) VALUES ($1, $2, $3)`, artist, track, durationSec)
	if err != nil {
		t.Fatalf("insert track_durations: %v", err)
	}
}

func utcScope(userID int) Scope {
	return Scope{UserID: userID, TZ: "UTC"}
}
