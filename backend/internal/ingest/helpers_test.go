package ingest

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

type timeoutErr string

func (e timeoutErr) Error() string   { return string(e) }
func (e timeoutErr) Timeout() bool   { return true }
func (e timeoutErr) Temporary() bool { return true }

func connectErr(msg string) error {
	return &url.Error{Op: "Get", URL: "https://example.test", Err: errors.New(msg)}
}

type listenSeed struct {
	artist     string
	artistRaw  string
	trackTitle string
	album      *string
	playedAt   int64
	albumMBID  *string
	trackMBID  *string
}

func addUser(t *testing.T, q db.Querier, username string) int {
	t.Helper()
	var id int
	err := q.QueryRow(context.Background(),
		`INSERT INTO users (username) VALUES ($1) RETURNING id`,
		username,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %q: %v", username, err)
	}
	return id
}

func seedListens(t *testing.T, q db.Querier, userID int, listens []listenSeed) {
	t.Helper()
	ctx := context.Background()
	for _, l := range listens {
		artistRaw := l.artistRaw
		if artistRaw == "" {
			artistRaw = l.artist
		}
		_, err := q.Exec(ctx, `INSERT INTO listens
			(user_id, artist, artist_raw, track_title, track_title_raw, album, album_raw, played_at, album_mbid, track_mbid)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT ON CONSTRAINT uq_listen_dedup DO NOTHING`,
			userID, l.artist, artistRaw, l.trackTitle, l.trackTitle, l.album, l.album,
			time.Unix(l.playedAt, 0).UTC(), l.albumMBID, l.trackMBID,
		)
		if err != nil {
			t.Fatalf("insert listen (%s, %s): %v", l.artist, l.trackTitle, err)
		}
	}
}
