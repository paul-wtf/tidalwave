package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

type raceSeed struct {
	artist string
	day    int
	n      int
}

var racePlays = []raceSeed{
	{"Early", 1, 3}, {"Steady", 1, 2}, {"Late", 1, 1},
	{"Steady", 2, 2}, {"Late", 2, 2},
	{"Late", 4, 4}, {"Never", 4, 1},
}

func seedRaceUser(t *testing.T, ctx context.Context, q db.Querier, plays []raceSeed) int {
	t.Helper()
	userID := addUser(t, ctx, q, "alice")
	var rows []listenSeed
	for _, p := range plays {
		for i := 0; i < p.n; i++ {
			rows = append(rows, listenSeed{
				artist:     p.artist,
				trackTitle: "t",
				album:      strPtr("LP"),
				playedAt:   utc(2024, time.June, p.day, 12, i, 0),
			})
		}
	}
	insertListens(t, ctx, q, userID, rows)
	return userID
}

func TestRaceRunningTotalsOfEveryTopArtist(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedRaceUser(t, ctx, tx, racePlays)

	res, err := ArtistRace(ctx, tx, utcScope(userID), "day", 2, SortListens)
	if err != nil {
		t.Fatalf("ArtistRace: %v", err)
	}
	want := ArtistRaceResult{
		Bucket:  "day",
		Sort:    SortListens,
		Periods: []string{"2024-06-01T00:00:00", "2024-06-02T00:00:00", "2024-06-04T00:00:00"},
		Artists: []RaceArtist{
			{Artist: "Late", ImageURL: nil, Totals: []int{1, 3, 7}},
			{Artist: "Steady", ImageURL: nil, Totals: []int{2, 4, 4}},
			{Artist: "Early", ImageURL: nil, Totals: []int{3, 3, 3}},
		},
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestRaceBreaksTiesByName(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedRaceUser(t, ctx, tx, []raceSeed{
		{"B", 1, 2}, {"A", 1, 2}, {"C", 1, 2}, {"C", 2, 1},
	})

	res, err := ArtistRace(ctx, tx, utcScope(userID), "day", 2, SortListens)
	if err != nil {
		t.Fatalf("ArtistRace: %v", err)
	}
	if len(res.Artists) != 3 ||
		res.Artists[0].Artist != "C" || !reflect.DeepEqual(res.Artists[0].Totals, []int{2, 3}) ||
		res.Artists[1].Artist != "A" || !reflect.DeepEqual(res.Artists[1].Totals, []int{2, 2}) ||
		res.Artists[2].Artist != "B" || !reflect.DeepEqual(res.Artists[2].Totals, []int{2, 2}) {
		t.Fatalf("Artists = %+v", res.Artists)
	}
}

func TestRaceStartsCountingAtRangeAndCarriesCovers(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedRaceUser(t, ctx, tx, racePlays)
	insertAlbumArt(t, ctx, tx, "Late", "LP", strPtr("https://img/late.jpg"), nil, nil)

	res, err := ArtistRace(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.June, 2, 0, 0, 0)),
		Until: timePtr(utc(2024, time.June, 5, 0, 0, 0)),
	}, "day", 1, SortListens)
	if err != nil {
		t.Fatalf("ArtistRace: %v", err)
	}
	if !reflect.DeepEqual(res.Periods, []string{"2024-06-02T00:00:00", "2024-06-04T00:00:00"}) {
		t.Fatalf("Periods = %v", res.Periods)
	}
	wantArtists := []RaceArtist{
		{Artist: "Late", ImageURL: strPtr("https://img/late.jpg"), Totals: []int{2, 6}},
	}
	if !reflect.DeepEqual(res.Artists, wantArtists) {
		t.Fatalf("Artists = %+v, want %+v", res.Artists, wantArtists)
	}
}

func TestRaceBucketsInUsersTimezoneAndByMonth(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.June, 30, 23, 30, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.July, 15, 0, 0, 0)},
	})

	berlin, err := ArtistRace(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"}, "month", 10, SortListens)
	if err != nil {
		t.Fatalf("ArtistRace berlin: %v", err)
	}
	if !reflect.DeepEqual(berlin.Periods, []string{"2024-07-01T00:00:00"}) {
		t.Fatalf("berlin.Periods = %v", berlin.Periods)
	}

	u, err := ArtistRace(ctx, tx, utcScope(userID), "month", 10, SortListens)
	if err != nil {
		t.Fatalf("ArtistRace utc: %v", err)
	}
	if !reflect.DeepEqual(u.Periods, []string{"2024-06-01T00:00:00", "2024-07-01T00:00:00"}) {
		t.Fatalf("utc.Periods = %v", u.Periods)
	}
}

func TestRacePicksBucketFromSpanWhenNoneGiven(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.March, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.June, 1, 0, 0, 0)},
	})

	r1, err := ArtistRace(ctx, tx, utcScope(userID), "", 10, SortListens)
	if err != nil || r1.Bucket != "month" {
		t.Fatalf("r1 = (%+v, %v), want bucket=month", r1, err)
	}
	r2, err := ArtistRace(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Until: timePtr(utc(2024, time.April, 1, 0, 0, 0)),
	}, "", 10, SortListens)
	if err != nil || r2.Bucket != "day" {
		t.Fatalf("r2 = (%+v, %v), want bucket=day", r2, err)
	}
	r3, err := ArtistRace(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.February, 15, 0, 0, 0)),
	}, "", 10, SortListens)
	if err != nil || r3.Bucket != "month" {
		t.Fatalf("r3 = (%+v, %v), want bucket=month", r3, err)
	}
	r4, err := ArtistRace(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.May, 1, 0, 0, 0)),
	}, "", 10, SortListens)
	if err != nil || r4.Bucket != "day" {
		t.Fatalf("r4 = (%+v, %v), want bucket=day", r4, err)
	}
}

func TestRaceWithoutListens(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	res, err := ArtistRace(ctx, tx, utcScope(userID), "", 10, SortListens)
	if err != nil {
		t.Fatalf("ArtistRace: %v", err)
	}
	want := ArtistRaceResult{
		Bucket:  "day",
		Sort:    SortListens,
		Periods: []string{},
		Artists: []RaceArtist{},
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestRaceSortByTime(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Short", trackTitle: "t1", playedAt: utc(2024, time.June, 1, 12, 0, 0), durationSec: intPtr(60)},
		{artist: "Short", trackTitle: "t2", playedAt: utc(2024, time.June, 1, 12, 5, 0), durationSec: intPtr(60)},
		{artist: "Long", trackTitle: "t1", playedAt: utc(2024, time.June, 1, 13, 0, 0), durationSec: intPtr(600)},
	})
	res, err := ArtistRace(ctx, tx, utcScope(userID), "day", 1, SortTime)
	if err != nil {
		t.Fatalf("ArtistRace time: %v", err)
	}
	if res.Sort != SortTime || len(res.Artists) != 1 || res.Artists[0].Artist != "Long" || !reflect.DeepEqual(res.Artists[0].Totals, []int{600}) {
		t.Fatalf("res = %+v", res)
	}
}
