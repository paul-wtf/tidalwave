package scrobble

import (
	"context"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func withFixedNow(t *testing.T, ts time.Time) {
	t.Helper()
	prev := nowFunc
	nowFunc = func() time.Time { return ts }
	t.Cleanup(func() { nowFunc = prev })
}

func TestSetPlayingAndCurrentWithAliasesAndExpiry(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	if _, err := tx.Exec(ctx, `
		INSERT INTO artist_merges (user_id, variant, canonical)
		VALUES ($1, 'Nova Rail, Kite Sun', 'Nova Rail')`, userID,
	); err != nil {
		t.Fatalf("insert artist_merge: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO album_merges (user_id, artist, variant, canonical)
		VALUES ($1, 'Nova Rail', 'Glass Hour (Deluxe)', 'Glass Hour')`, userID,
	); err != nil {
		t.Fatalf("insert album_merge: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO track_merges (user_id, artist, variant, canonical)
		VALUES ($1, 'Nova Rail', 'Glas Hour', 'Glass Hour')`, userID,
	); err != nil {
		t.Fatalf("insert track_merge: %v", err)
	}

	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	withFixedNow(t, base)

	err := SetPlaying(ctx, tx, userID, SubmittedListen{
		Artist:      "Nova Rail, Kite Sun",
		Track:       "Glas Hour",
		Album:       strPtr("Glass Hour (Deluxe)"),
		DurationSec: intPtr(200),
	})
	if err != nil {
		t.Fatalf("SetPlaying: %v", err)
	}

	cur, err := Current(ctx, tx, userID)
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if cur == nil || cur.Artist != "Nova Rail" || cur.Track != "Glass Hour" || cur.Album == nil || *cur.Album != "Glass Hour" {
		t.Fatalf("Current = %+v, want Nova Rail / Glass Hour / Glass Hour", cur)
	}

	nowFunc = func() time.Time { return base.Add(201 * time.Second) }
	cur, err = Current(ctx, tx, userID)
	if err != nil {
		t.Fatalf("Current after expiry: %v", err)
	}
	if cur != nil {
		t.Fatalf("Current after expiry = %+v, want nil", cur)
	}
}

func TestSetPlayingFallbackWithoutDuration(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	withFixedNow(t, base)

	if err := SetPlaying(ctx, tx, userID, SubmittedListen{
		Artist: "Nova Rail",
		Track:  "Glass Hour",
	}); err != nil {
		t.Fatalf("SetPlaying: %v", err)
	}

	nowFunc = func() time.Time { return base.Add(9 * time.Minute) }
	cur, err := Current(ctx, tx, userID)
	if err != nil {
		t.Fatalf("Current at 9m: %v", err)
	}
	if cur == nil {
		t.Fatalf("Current at 9m = nil, want active")
	}

	nowFunc = func() time.Time { return base.Add(11 * time.Minute) }
	cur, err = Current(ctx, tx, userID)
	if err != nil {
		t.Fatalf("Current at 11m: %v", err)
	}
	if cur != nil {
		t.Fatalf("Current at 11m = %+v, want nil", cur)
	}
}

func TestClearIfPlayingWithoutLengthClearsImmediately(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	withFixedNow(t, base)

	if err := SetPlaying(ctx, tx, userID, SubmittedListen{Artist: "Nova Rail", Track: "Glass Hour"}); err != nil {
		t.Fatalf("SetPlaying: %v", err)
	}

	// Non-matching track leaves now_playing intact.
	if err := ClearIfPlaying(ctx, tx, userID, []SubmittedListen{makeSL(withTrack("Other Track"))}); err != nil {
		t.Fatalf("ClearIfPlaying non-match: %v", err)
	}
	cur, err := Current(ctx, tx, userID)
	if err != nil || cur == nil {
		t.Fatalf("Current after non-match = (%+v, %v), want active", cur, err)
	}

	if err := ClearIfPlaying(ctx, tx, userID, []SubmittedListen{makeSL()}); err != nil {
		t.Fatalf("ClearIfPlaying match: %v", err)
	}
	cur, err = Current(ctx, tx, userID)
	if err != nil || cur != nil {
		t.Fatalf("Current after match = (%+v, %v), want nil", cur, err)
	}
}

func TestClearIfPlayingMidTrackKeepsUntilTrackEnds(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	withFixedNow(t, base)

	if err := SetPlaying(ctx, tx, userID, SubmittedListen{Artist: "Nova Rail", Track: "Glass Hour"}); err != nil {
		t.Fatalf("SetPlaying: %v", err)
	}

	started := base.Add(-100 * time.Second)
	if err := ClearIfPlaying(ctx, tx, userID, []SubmittedListen{{
		Artist:      "Nova Rail",
		Track:       "Glass Hour",
		ListenedAt:  &started,
		DurationSec: intPtr(200),
	}}); err != nil {
		t.Fatalf("ClearIfPlaying mid-track: %v", err)
	}

	cur, err := Current(ctx, tx, userID)
	if err != nil || cur == nil {
		t.Fatalf("Current mid-track = (%+v, %v), want active", cur, err)
	}

	nowFunc = func() time.Time { return started.Add(201 * time.Second) }
	cur, err = Current(ctx, tx, userID)
	if err != nil || cur != nil {
		t.Fatalf("Current after track end = (%+v, %v), want nil", cur, err)
	}
}

func TestClearIfPlayingTrackAlreadyOverClearsImmediately(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	withFixedNow(t, base)

	if err := SetPlaying(ctx, tx, userID, SubmittedListen{Artist: "Nova Rail", Track: "Glass Hour"}); err != nil {
		t.Fatalf("SetPlaying: %v", err)
	}

	started := base.Add(-500 * time.Second)
	if err := ClearIfPlaying(ctx, tx, userID, []SubmittedListen{{
		Artist:      "Nova Rail",
		Track:       "Glass Hour",
		ListenedAt:  &started,
		DurationSec: intPtr(200),
	}}); err != nil {
		t.Fatalf("ClearIfPlaying already over: %v", err)
	}

	cur, err := Current(ctx, tx, userID)
	if err != nil || cur != nil {
		t.Fatalf("Current after track already over = (%+v, %v), want nil", cur, err)
	}
}
