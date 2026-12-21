package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func seedDecades(t *testing.T, ctx context.Context, q db.Querier) int {
	t.Helper()
	aliceID := addUser(t, ctx, q, "alice")
	bobID := addUser(t, ctx, q, "bob")

	insertListens(t, ctx, q, aliceID, []listenSeed{
		{artist: "Bonnie Raitt", trackTitle: "t", album: strPtr("Streetlights"), playedAt: utc(2024, time.June, 1, 0, 0, 0)},
		{artist: "Bonnie Raitt", trackTitle: "t", album: strPtr("Streetlights"), playedAt: utc(2024, time.June, 2, 0, 0, 0)},
		{artist: "Morcheeba", trackTitle: "t", album: strPtr("Big Calm"), playedAt: utc(2024, time.June, 3, 0, 0, 0)},
		{artist: "Aphex Twin", trackTitle: "t", album: strPtr("Drukqs"), playedAt: utc(2024, time.June, 4, 0, 0, 0)},
		{artist: "Asked", trackTitle: "t", album: strPtr("No date"), playedAt: utc(2024, time.June, 5, 0, 0, 0), albumMBID: strPtr("rel-asked")},
		{artist: "Waiting", trackTitle: "t", album: strPtr("Has an id"), playedAt: utc(2024, time.June, 6, 0, 0, 0), albumMBID: strPtr("rel-waiting")},
		{artist: "Plain", trackTitle: "t", album: strPtr("No id"), playedAt: utc(2024, time.June, 7, 0, 0, 0)},
		{artist: "Single", trackTitle: "t", album: nil, playedAt: utc(2024, time.June, 8, 0, 0, 0)},
		{artist: "Morcheeba", trackTitle: "t", album: strPtr("Big Calm"), playedAt: utc(2023, time.January, 1, 0, 0, 0)},
	})
	insertListens(t, ctx, q, bobID, []listenSeed{
		{artist: "Morcheeba", trackTitle: "t", album: strPtr("Big Calm"), playedAt: utc(2024, time.June, 1, 0, 0, 0)},
	})
	insertAlbumYear(t, ctx, q, "Bonnie Raitt", "Streetlights", intPtr(1974))
	insertAlbumYear(t, ctx, q, "Morcheeba", "Big Calm", intPtr(1998))
	insertAlbumYear(t, ctx, q, "Aphex Twin", "Drukqs", intPtr(2001))
	insertAlbumYear(t, ctx, q, "Asked", "No date", nil)
	return aliceID
}

func TestDecadesCountListensWithoutGaps(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedDecades(t, ctx, tx)

	res, err := Decades(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.June, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.July, 1, 0, 0, 0)),
	})
	if err != nil {
		t.Fatalf("Decades: %v", err)
	}
	want := DecadesResult{
		Decades: []DecadeCount{
			{Decade: 1970, Listens: 2},
			{Decade: 1980, Listens: 0},
			{Decade: 1990, Listens: 1},
			{Decade: 2000, Listens: 1},
		},
		Known:   4,
		Unknown: 4,
		Pending: 1,
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestDecadesFollowRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedDecades(t, ctx, tx)

	res, err := Decades(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2023, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2023, time.February, 1, 0, 0, 0)),
	})
	if err != nil {
		t.Fatalf("Decades: %v", err)
	}
	want := DecadesResult{
		Decades: []DecadeCount{{Decade: 1990, Listens: 1}},
		Known:   1,
		Unknown: 0,
		Pending: 0,
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestDecadesWithoutListens(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedDecades(t, ctx, tx)

	res, err := Decades(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2020, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2020, time.February, 1, 0, 0, 0)),
	})
	if err != nil {
		t.Fatalf("Decades: %v", err)
	}
	want := DecadesResult{Decades: []DecadeCount{}, Known: 0, Unknown: 0, Pending: 0}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestDecadesCountsAlbumArtMBIDAsPending(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Imported", trackTitle: "t", album: strPtr("Fav"), playedAt: utc(2024, time.June, 1, 0, 0, 0)},
	})
	insertAlbumArt(t, ctx, tx, "Imported", "Fav", nil, strPtr("rel-from-cover"), nil)

	res, err := Decades(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("Decades: %v", err)
	}
	want := DecadesResult{Decades: []DecadeCount{}, Known: 0, Unknown: 1, Pending: 1}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}
