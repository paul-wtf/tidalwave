package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestNowPlayingReturnsNilWhenNoneOrExpired(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "np1")

	got, err := NowPlaying(ctx, tx, userID)
	if err != nil {
		t.Fatalf("NowPlaying empty: %v", err)
	}
	if got != nil {
		t.Fatalf("got %+v, want nil", got)
	}

	past := time.Now().UTC().Add(-time.Minute)
	if _, err := tx.Exec(ctx, `
		INSERT INTO now_playing (user_id, artist, track, album, started_at, expires_at)
		VALUES ($1, 'Daft Punk', 'One More Time', 'Discovery', $2, $3)`,
		userID, past.Add(-5*time.Minute), past,
	); err != nil {
		t.Fatalf("insert expired now_playing: %v", err)
	}
	got, err = NowPlaying(ctx, tx, userID)
	if err != nil {
		t.Fatalf("NowPlaying expired: %v", err)
	}
	if got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
}

func TestNowPlayingReturnsActiveTrackWithAndWithoutArt(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "np2")

	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
		INSERT INTO now_playing (user_id, artist, track, album, started_at, expires_at)
		VALUES ($1, 'Daft Punk', 'Aerodynamic', 'Discovery', $2, $3)`,
		userID, now, now.Add(5*time.Minute),
	); err != nil {
		t.Fatalf("insert now_playing: %v", err)
	}

	got, err := NowPlaying(ctx, tx, userID)
	if err != nil {
		t.Fatalf("NowPlaying without art: %v", err)
	}
	want := &NowPlayingResult{
		Track:    "Aerodynamic",
		Artist:   "Daft Punk",
		Album:    strPtr("Discovery"),
		ImageURL: nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	insertAlbumArt(t, ctx, tx, "Daft Punk", "Discovery", strPtr("https://img/disc.jpg"), nil, nil)
	got, err = NowPlaying(ctx, tx, userID)
	if err != nil {
		t.Fatalf("NowPlaying with art: %v", err)
	}
	want.ImageURL = strPtr("https://img/disc.jpg")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
