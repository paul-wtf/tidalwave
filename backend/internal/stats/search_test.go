package stats

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func seedSearch(t *testing.T, ctx context.Context, q db.Querier) int {
	t.Helper()
	userID := addUser(t, ctx, q, "alice")
	insertListens(t, ctx, q, userID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "Around the World", album: strPtr("Homework"), playedAt: utc(2026, time.October, 1, 12, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Around the World", album: strPtr("Homework"), playedAt: utc(2026, time.October, 2, 12, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Da Funk", album: strPtr("Homework"), playedAt: utc(2026, time.October, 3, 12, 0, 0)},
		{artist: "Daftside", trackTitle: "Worldwide", album: strPtr("Planet"), playedAt: utc(2026, time.October, 20, 12, 0, 0)},
		{artist: "Kavinsky", trackTitle: "Nightcall", album: strPtr("OutRun"), playedAt: utc(2026, time.October, 21, 12, 0, 0)},
		{artist: "100% Fun", trackTitle: "50%_off", album: nil, playedAt: utc(2026, time.October, 22, 12, 0, 0)},
	})
	insertAlbumArt(t, ctx, q, "Daft Punk", "Homework", strPtr("https://img/homework.jpg"), nil, nil)
	return userID
}

func TestSearchMatchesSubstringsCaseInsensitively(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedSearch(t, ctx, tx)

	res, err := Search(ctx, tx, utcScope(userID), "DAFT")
	if err != nil {
		t.Fatalf("Search DAFT: %v", err)
	}
	wantArtists := []SearchArtist{
		{Artist: "Daft Punk", Count: 3, ImageURL: strPtr("https://img/homework.jpg")},
		{Artist: "Daftside", Count: 1, ImageURL: nil},
	}
	if !reflect.DeepEqual(res.Artists, wantArtists) || len(res.Albums) != 0 || len(res.Tracks) != 0 {
		t.Fatalf("DAFT: got %+v", res)
	}

	res, err = Search(ctx, tx, utcScope(userID), "world")
	if err != nil {
		t.Fatalf("Search world: %v", err)
	}
	wantTracks := []SearchTrack{
		{Track: "Around the World", Artist: "Daft Punk", Count: 2},
		{Track: "Worldwide", Artist: "Daftside", Count: 1},
	}
	if len(res.Artists) != 0 || !reflect.DeepEqual(res.Tracks, wantTracks) {
		t.Fatalf("world: got %+v", res)
	}

	res, err = Search(ctx, tx, utcScope(userID), "homew")
	if err != nil {
		t.Fatalf("Search homew: %v", err)
	}
	wantAlbums := []SearchAlbum{
		{Album: "Homework", Artist: "Daft Punk", Count: 3, ImageURL: strPtr("https://img/homework.jpg")},
	}
	if !reflect.DeepEqual(res.Albums, wantAlbums) {
		t.Fatalf("homew: got %+v", res)
	}
}

func TestSearchOrdersByListensInRangeThenAllTime(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedSearch(t, ctx, tx)

	scope := Scope{UserID: userID, TZ: "UTC", Since: timePtr(utc(2026, time.October, 15, 0, 0, 0))}
	res, err := Search(ctx, tx, scope, "daft")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	want := []SearchArtist{
		{Artist: "Daftside", Count: 1, ImageURL: nil},
		{Artist: "Daft Punk", Count: 0, ImageURL: strPtr("https://img/homework.jpg")},
	}
	if !reflect.DeepEqual(res.Artists, want) {
		t.Fatalf("got %+v, want %+v", res.Artists, want)
	}
}

func TestSearchTreatsLikeWildcardsLiterally(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedSearch(t, ctx, tx)

	pct, err := Search(ctx, tx, utcScope(userID), "%")
	if err != nil || len(pct.Artists) != 1 || pct.Artists[0].Artist != "100% Fun" || len(pct.Tracks) != 1 || pct.Tracks[0].Track != "50%_off" {
		t.Fatalf("pct: %+v err=%v", pct, err)
	}

	us, err := Search(ctx, tx, utcScope(userID), "_")
	if err != nil || len(us.Artists) != 0 || len(us.Tracks) != 1 || us.Tracks[0].Track != "50%_off" {
		t.Fatalf("underscore: %+v err=%v", us, err)
	}
}

func TestSearchReturnsAtMostFivePerKind(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	var rows []listenSeed
	for i := 0; i < 7; i++ {
		rows = append(rows, listenSeed{
			artist:     fmt.Sprintf("Band %d", i),
			trackTitle: fmt.Sprintf("Song %d", i),
			album:      strPtr(fmt.Sprintf("Record %d", i)),
			playedAt:   utc(2026, time.October, 1+i, 12, 0, 0),
		})
	}
	insertListens(t, ctx, tx, userID, rows)

	r1, _ := Search(ctx, tx, utcScope(userID), "band")
	r2, _ := Search(ctx, tx, utcScope(userID), "song")
	r3, _ := Search(ctx, tx, utcScope(userID), "record")
	if len(r1.Artists) != 5 || len(r2.Tracks) != 5 || len(r3.Albums) != 5 {
		t.Fatalf("lens=(%d, %d, %d), want (5, 5, 5)", len(r1.Artists), len(r2.Tracks), len(r3.Albums))
	}
}

func TestSearchBlankQueryReturnsNothing(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedSearch(t, ctx, tx)

	res, err := Search(ctx, tx, utcScope(userID), "  ")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	want := SearchResults{Artists: []SearchArtist{}, Albums: []SearchAlbum{}, Tracks: []SearchTrack{}}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestSharedSearchNeverLeavesShareRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedSearch(t, ctx, tx)

	floor := utc(2026, time.October, 15, 0, 0, 0)
	ceiling := utc(2026, time.October, 22, 0, 0, 0)
	scope := Scope{UserID: userID, TZ: "UTC", Since: &floor, Until: &ceiling, Floor: &floor, Ceiling: &ceiling, Shared: true}

	daft, _ := Search(ctx, tx, scope, "daft")
	if !reflect.DeepEqual(daft.Artists, []SearchArtist{{Artist: "Daftside", Count: 1, ImageURL: nil}}) {
		t.Fatalf("daft=%+v", daft)
	}
	hw, _ := Search(ctx, tx, scope, "homework")
	if len(hw.Albums) != 0 {
		t.Fatalf("homework=%+v", hw)
	}
	around, _ := Search(ctx, tx, scope, "around")
	if len(around.Tracks) != 0 {
		t.Fatalf("around=%+v", around)
	}
	fun, _ := Search(ctx, tx, scope, "fun")
	if len(fun.Artists) != 0 {
		t.Fatalf("fun=%+v", fun)
	}
}
