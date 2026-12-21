package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestYearBoundsAndYearScope(t *testing.T) {
	since, until := YearBounds(2024, "Europe/Berlin")
	if since != utc(2023, time.December, 31, 23, 0, 0) || until != utc(2024, time.December, 31, 23, 0, 0) {
		t.Fatalf("YearBounds = (%v, %v)", since, until)
	}

	base := Scope{UserID: 1, TZ: "UTC"}
	ys := YearScope(base, 2024)
	if ys == nil || *ys.Since != utc(2024, time.January, 1, 0, 0, 0) || *ys.Until != utc(2025, time.January, 1, 0, 0, 0) {
		t.Fatalf("YearScope = %+v", ys)
	}

	partialFloor := Scope{UserID: 1, TZ: "UTC", Floor: timePtr(utc(2024, time.February, 1, 0, 0, 0))}
	if YearScope(partialFloor, 2024) != nil {
		t.Fatalf("expected nil when floor is inside year")
	}
	partialCeiling := Scope{UserID: 1, TZ: "UTC", Ceiling: timePtr(utc(2024, time.December, 1, 0, 0, 0))}
	if YearScope(partialCeiling, 2024) != nil {
		t.Fatalf("expected nil when ceiling is inside year")
	}
}

func TestYearsRespectsTZAndShareBounds(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "yr1")

	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t1", playedAt: utc(2023, time.December, 31, 23, 30, 0)},
		{artist: "A", trackTitle: "t2", playedAt: utc(2024, time.June, 1, 12, 0, 0)},
		{artist: "A", trackTitle: "t3", playedAt: utc(2025, time.March, 1, 12, 0, 0)},
	})

	berlin, err := Years(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"})
	if err != nil {
		t.Fatalf("Years berlin: %v", err)
	}
	wantBerlin := []YearCount{{Year: 2025, Listens: 1}, {Year: 2024, Listens: 2}}
	if !reflect.DeepEqual(berlin, wantBerlin) {
		t.Fatalf("berlin = %+v, want %+v", berlin, wantBerlin)
	}

	shared, err := Years(ctx, tx, Scope{
		UserID:  userID,
		TZ:      "UTC",
		Floor:   timePtr(utc(2024, time.January, 1, 0, 0, 0)),
		Ceiling: timePtr(utc(2025, time.June, 1, 0, 0, 0)),
		Shared:  true,
	})
	if err != nil {
		t.Fatalf("Years shared: %v", err)
	}
	wantShared := []YearCount{{Year: 2024, Listens: 1}}
	if !reflect.DeepEqual(shared, wantShared) {
		t.Fatalf("shared = %+v, want %+v", shared, wantShared)
	}
}

func TestYearInReviewFullAndEmpty(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "yr2")

	insertArtistTags(t, ctx, tx, "Daft Punk", []string{"electronic"})
	insertAlbumArt(t, ctx, tx, "Daft Punk", "Discovery", strPtr("https://img/disc.jpg"), nil, nil)
	insertAlbumYear(t, ctx, tx, "Daft Punk", "Discovery", intPtr(2001))

	rows := []listenSeed{
		{artist: "Old", trackTitle: "o1", playedAt: utc(2023, time.May, 1, 12, 0, 0), durationSec: intPtr(180)},
		{artist: "Old", trackTitle: "o2", playedAt: utc(2024, time.January, 10, 10, 0, 0), durationSec: intPtr(100)},
		{artist: "Daft Punk", trackTitle: "t1", album: strPtr("Discovery"), playedAt: utc(2024, time.January, 10, 11, 0, 0), durationSec: intPtr(300)},
		{artist: "Daft Punk", trackTitle: "t2", album: strPtr("Discovery"), playedAt: utc(2024, time.January, 10, 11, 5, 0), durationSec: intPtr(300)},
		{artist: "Daft Punk", trackTitle: "t3", album: strPtr("Discovery"), playedAt: utc(2024, time.January, 11, 12, 0, 0), durationSec: intPtr(200)},
	}
	insertListens(t, ctx, tx, userID, rows)

	scoped := YearScope(utcScope(userID), 2024)
	rev, err := YearInReview(ctx, tx, *scoped, 2024, true, SortListens)
	if err != nil {
		t.Fatalf("YearInReview: %v", err)
	}
	if rev.Year != 2024 || rev.Summary.TotalListens != 4 {
		t.Fatalf("Summary = %+v", rev.Summary)
	}
	if rev.Previous == nil || rev.Previous.TotalListens != 1 {
		t.Fatalf("Previous = %+v", rev.Previous)
	}
	if len(rev.Months) != 12 || rev.Months[0].Listens != 4 || rev.Months[0].TopArtist == nil || *rev.Months[0].TopArtist != "Daft Punk" {
		t.Fatalf("Months[0] = %+v", rev.Months[0])
	}
	if rev.Months[1].Listens != 0 || rev.Months[1].TopArtist != nil {
		t.Fatalf("Months[1] = %+v", rev.Months[1])
	}
	if rev.BusiestDay == nil || rev.BusiestDay.Date != "2024-01-10" || rev.BusiestDay.Listens != 3 ||
		rev.BusiestDay.TopArtist == nil || *rev.BusiestDay.TopArtist != "Daft Punk" {
		t.Fatalf("BusiestDay = %+v", rev.BusiestDay)
	}
	if rev.FirstListen == nil || rev.FirstListen.Track != "o2" || rev.LastListen == nil || rev.LastListen.Track != "t3" {
		t.Fatalf("First=%+v Last=%+v", rev.FirstListen, rev.LastListen)
	}
	if rev.NewArtists.Count != 1 || len(rev.NewArtists.Top) != 1 || rev.NewArtists.Top[0].Artist != "Daft Punk" {
		t.Fatalf("NewArtists = %+v", rev.NewArtists)
	}
	if rev.LongestStreak == nil || rev.LongestStreak.Days != 2 {
		t.Fatalf("LongestStreak = %+v", rev.LongestStreak)
	}

	emptyScoped := YearScope(utcScope(userID), 2020)
	emptyRev, err := YearInReview(ctx, tx, *emptyScoped, 2020, false, SortTime)
	if err != nil {
		t.Fatalf("YearInReview empty: %v", err)
	}
	if emptyRev.Previous != nil || emptyRev.BusiestDay != nil || emptyRev.FirstListen != nil ||
		emptyRev.LastListen != nil || emptyRev.LongestStreak != nil || len(emptyRev.Months) != 12 {
		t.Fatalf("emptyRev = %+v", emptyRev)
	}
}
