package scrobble

import (
	"context"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestMergedTrackSpellingStillMatchesTheSamePlay(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "bob")

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx, `
		INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, source)
		VALUES ($1, 'Nova Rail', 'Nova Rail', 'Glass Hours', 'Glas Hour', $2, 'scrobble')`,
		userID, t0,
	); err != nil {
		t.Fatalf("insert listen: %v", err)
	}

	play := PlayKey{
		ArtistRaw: "Nova Rail",
		Artist:    "Nova Rail",
		Track:     "Glas Hour",
		PlayedAt:  t0.Add(5 * time.Second),
	}
	got, err := Covered(ctx, tx, userID, []PlayKey{play}, CoveredOptions{})
	if err != nil {
		t.Fatalf("Covered: %v", err)
	}
	if _, ok := got[0]; !ok || len(got) != 1 {
		t.Fatalf("Covered = %v, want {0}", got)
	}
}

func TestMorePlaysThanOneStatementCanBind(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx, `
		INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, source)
		VALUES ($1, 'Nova Rail', 'Nova Rail', 'Glass Hour', 'Glass Hour', $2, 'scrobble')`,
		userID, t0.Add(time.Duration(17000*4)*time.Minute),
	); err != nil {
		t.Fatalf("insert listen: %v", err)
	}

	plays := make([]PlayKey, 17001)
	for i := range plays {
		plays[i] = PlayKey{
			ArtistRaw: "Nova Rail",
			Artist:    "Nova Rail",
			Track:     "Glass Hour",
			PlayedAt:  t0.Add(time.Duration(4*i) * time.Minute),
		}
	}

	got, err := Covered(ctx, tx, userID, plays, CoveredOptions{OnlySource: strPtr("scrobble")})
	if err != nil {
		t.Fatalf("Covered: %v", err)
	}
	if _, ok := got[17000]; !ok || len(got) != 1 {
		t.Fatalf("Covered = %v, want {17000}", got)
	}
}

func TestCoveredRespectsOnlySourceAndEmptyInput(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "carol")

	empty, err := Covered(ctx, tx, userID, nil, CoveredOptions{})
	if err != nil {
		t.Fatalf("Covered empty: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("Covered empty = %v, want empty", empty)
	}

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx, `
		INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, source)
		VALUES ($1, 'Nova Rail', 'Nova Rail', 'Glass Hour', 'Glass Hour', $2, 'spotify')`,
		userID, t0,
	); err != nil {
		t.Fatalf("insert listen: %v", err)
	}

	plays := []PlayKey{{
		ArtistRaw: "Nova Rail",
		Artist:    "Nova Rail",
		Track:     "Glass Hour",
		PlayedAt:  t0.Add(10 * time.Second),
	}}
	got, err := Covered(ctx, tx, userID, plays, CoveredOptions{OnlySource: strPtr("scrobble")})
	if err != nil {
		t.Fatalf("Covered filtered: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Covered with only_source=scrobble = %v, want empty", got)
	}
}
