package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func seedGenres(t *testing.T, ctx context.Context, q db.Querier) int {
	t.Helper()
	aliceID := addUser(t, ctx, q, "alice")
	bobID := addUser(t, ctx, q, "bob")

	insertListens(t, ctx, q, aliceID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "t", playedAt: utc(2024, time.June, 1, 0, 0, 0)},
		{artist: "Daft Punk", trackTitle: "t", playedAt: utc(2024, time.June, 2, 0, 0, 0)},
		{artist: "Daft Punk", trackTitle: "t", playedAt: utc(2024, time.June, 3, 0, 0, 0)},
		{artist: "Justice", trackTitle: "t", playedAt: utc(2024, time.June, 4, 0, 0, 0)},
		{artist: "Justice", trackTitle: "t", playedAt: utc(2024, time.June, 5, 0, 0, 0)},
		{artist: "Kavinsky", trackTitle: "t", playedAt: utc(2024, time.June, 6, 0, 0, 0)},
		{artist: "Untagged", trackTitle: "t", playedAt: utc(2024, time.June, 7, 0, 0, 0)},
		{artist: "Tagless", trackTitle: "t", playedAt: utc(2024, time.June, 8, 0, 0, 0)},
		{artist: "Daft Punk", trackTitle: "t", playedAt: utc(2023, time.January, 1, 0, 0, 0)},
	})
	insertListens(t, ctx, q, bobID, []listenSeed{
		{artist: "Slayer", trackTitle: "t", playedAt: utc(2024, time.June, 1, 0, 0, 0)},
	})
	insertArtistTags(t, ctx, q, "Daft Punk", []string{"electronic", "house", "french house", "dance"})
	insertArtistTags(t, ctx, q, "Justice", []string{"electronic", "house"})
	insertArtistTags(t, ctx, q, "Kavinsky", []string{"synthwave"})
	insertArtistTags(t, ctx, q, "Tagless", []string{})
	insertArtistTags(t, ctx, q, "Slayer", []string{"thrash metal"})
	return aliceID
}

func juneScope(userID int) Scope {
	return Scope{
		UserID: userID,
		TZ:     "UTC",
		Since:  timePtr(utc(2024, time.June, 1, 0, 0, 0)),
		Until:  timePtr(utc(2024, time.July, 1, 0, 0, 0)),
	}
}

func TestGenresCountTopThreeTags(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGenres(t, ctx, tx)

	res, err := Genres(ctx, tx, juneScope(userID), 20, SortListens)
	if err != nil {
		t.Fatalf("Genres: %v", err)
	}
	want := []GenreCount{
		{Genre: "electronic", Listens: 5, Seconds: 0, Artists: 2},
		{Genre: "house", Listens: 5, Seconds: 0, Artists: 2},
		{Genre: "french house", Listens: 3, Seconds: 0, Artists: 1},
		{Genre: "synthwave", Listens: 1, Seconds: 0, Artists: 1},
	}
	if !reflect.DeepEqual(res.Genres, want) {
		t.Fatalf("got %+v, want %+v", res.Genres, want)
	}
}

func TestGenresReportLookedUpArtists(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGenres(t, ctx, tx)

	res, err := Genres(ctx, tx, juneScope(userID), 20, SortListens)
	if err != nil {
		t.Fatalf("Genres: %v", err)
	}
	if res.Artists != 5 || res.TaggedArtists != 4 {
		t.Fatalf("got (%d, %d), want (5, 4)", res.Artists, res.TaggedArtists)
	}

	earlier, err := Genres(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2023, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2023, time.February, 1, 0, 0, 0)),
	}, 20, SortListens)
	if err != nil {
		t.Fatalf("Genres earlier: %v", err)
	}
	want := GenresResult{
		Genres: []GenreCount{
			{Genre: "electronic", Listens: 1, Seconds: 0, Artists: 1},
			{Genre: "french house", Listens: 1, Seconds: 0, Artists: 1},
			{Genre: "house", Listens: 1, Seconds: 0, Artists: 1},
		},
		Artists:       1,
		TaggedArtists: 1,
	}
	if !reflect.DeepEqual(earlier, want) {
		t.Fatalf("got %+v, want %+v", earlier, want)
	}
}

func TestGenresLimit(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGenres(t, ctx, tx)

	res, err := Genres(ctx, tx, juneScope(userID), 1, SortListens)
	if err != nil || len(res.Genres) != 1 || res.Genres[0].Genre != "electronic" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestGenreDetailTotalsFollowRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGenres(t, ctx, tx)

	got, err := GetGenreDetail(ctx, tx, juneScope(userID), "House")
	if err != nil {
		t.Fatalf("GetGenreDetail: %v", err)
	}
	wantJune := &GenreDetail{Genre: "house", Listens: 5, Seconds: 0, Artists: 2, UnknownDurationListens: 5}
	if !reflect.DeepEqual(got, wantJune) {
		t.Fatalf("got %+v, want %+v", got, wantJune)
	}

	all, err := GetGenreDetail(ctx, tx, utcScope(userID), "house")
	if err != nil {
		t.Fatalf("GetGenreDetail all: %v", err)
	}
	wantAll := &GenreDetail{Genre: "house", Listens: 6, Seconds: 0, Artists: 2, UnknownDurationListens: 6}
	if !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("got %+v, want %+v", all, wantAll)
	}
}

func TestGenreDetailNilOutsideTopThreeOrBounds(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGenres(t, ctx, tx)

	if d, err := GetGenreDetail(ctx, tx, utcScope(userID), "dance"); err != nil || d != nil {
		t.Fatalf("dance: got %+v err=%v", d, err)
	}
	if d, err := GetGenreDetail(ctx, tx, utcScope(userID), "thrash metal"); err != nil || d != nil {
		t.Fatalf("thrash metal: got %+v err=%v", d, err)
	}
	shared := Scope{
		UserID:  userID,
		TZ:      "UTC",
		Since:   timePtr(utc(2023, time.January, 1, 0, 0, 0)),
		Until:   timePtr(utc(2023, time.February, 1, 0, 0, 0)),
		Floor:   timePtr(utc(2023, time.January, 1, 0, 0, 0)),
		Ceiling: timePtr(utc(2023, time.February, 1, 0, 0, 0)),
		Shared:  true,
	}
	if d, err := GetGenreDetail(ctx, tx, shared, "synthwave"); err != nil || d != nil {
		t.Fatalf("synthwave in shared: got %+v err=%v", d, err)
	}
	d, err := GetGenreDetail(ctx, tx, shared, "house")
	if err != nil || d == nil || d.Listens != 1 {
		t.Fatalf("house in shared: got %+v err=%v", d, err)
	}
}

func TestTopArtistsAndMetricsFilterByGenre(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGenres(t, ctx, tx)
	scope := juneScope(userID)

	rows, err := TopArtists(ctx, tx, scope, 20, strPtr("house"), SortListens)
	if err != nil || len(rows) != 2 || rows[0].Artist != "Daft Punk" || rows[0].Count != 3 || rows[1].Artist != "Justice" || rows[1].Count != 2 {
		t.Fatalf("TopArtists house: %+v err=%v", rows, err)
	}
	empty, err := TopArtists(ctx, tx, scope, 20, strPtr("dance"), SortListens)
	if err != nil || len(empty) != 0 {
		t.Fatalf("TopArtists dance: %+v err=%v", empty, err)
	}
	points, err := MetricsOverTime(ctx, tx, scope, "month", nil, nil, nil, strPtr("house"))
	if err != nil || len(points) != 1 || points[0].Listens != 5 || points[0].Artists != 2 {
		t.Fatalf("MetricsOverTime house: %+v err=%v", points, err)
	}
}
