package stats

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func seedBasic(t *testing.T, ctx context.Context, q db.Querier) int {
	t.Helper()
	userID := addUser(t, ctx, q, "alice")
	insertListens(t, ctx, q, userID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "a", playedAt: time.Unix(0, 0).UTC()},
		{artist: "Daft Punk", trackTitle: "b", playedAt: time.Unix(86400, 0).UTC()},
		{artist: "Kavinsky", trackTitle: "c", playedAt: time.Unix(172800, 0).UTC()},
	})
	return userID
}

func seedGreatestHits(t *testing.T, ctx context.Context, q db.Querier) int {
	t.Helper()
	userID := addUser(t, ctx, q, "alice")
	insertListens(t, ctx, q, userID, []listenSeed{
		{artist: "A", trackTitle: "x", album: strPtr("Greatest Hits"), playedAt: time.Unix(0, 0).UTC()},
		{artist: "A", trackTitle: "y", album: strPtr("Greatest Hits"), playedAt: time.Unix(86400, 0).UTC()},
		{artist: "B", trackTitle: "z", album: strPtr("Greatest Hits"), playedAt: time.Unix(172800, 0).UTC()},
	})
	return userID
}

func TestTopArtistsRanksByCount(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedBasic(t, ctx, tx)

	rows, err := TopArtists(ctx, tx, utcScope(userID), 10, nil, SortListens)
	if err != nil {
		t.Fatalf("TopArtists: %v", err)
	}
	want := []ArtistCount{
		{Artist: "Daft Punk", Count: 2, Seconds: 0, ImageURL: nil},
		{Artist: "Kavinsky", Count: 1, Seconds: 0, ImageURL: nil},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}

func TestTopTracksIncludesArtist(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedBasic(t, ctx, tx)

	rows, err := TopTracks(ctx, tx, utcScope(userID), 10, nil, nil, nil, SortListens)
	if err != nil {
		t.Fatalf("TopTracks: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("len=%d, want 3", len(rows))
	}
	for _, r := range rows {
		if r.Count != 1 {
			t.Fatalf("unexpected count %d for %+v", r.Count, r)
		}
		if (r.Track == "a" || r.Track == "b") && r.Artist != "Daft Punk" {
			t.Fatalf("unexpected artist %q for track %q", r.Artist, r.Track)
		}
	}
}

func TestTopTracksCarryTheCoverOfTheirMostPlayedAlbum(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	discovery, alive := strPtr("Discovery"), strPtr("Alive 2007")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: discovery, playedAt: utc(2024, time.March, 1, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: discovery, playedAt: utc(2024, time.March, 2, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: discovery, playedAt: utc(2024, time.March, 3, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: alive, playedAt: utc(2024, time.April, 1, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Storm", album: strPtr("Unknown"), playedAt: utc(2024, time.March, 4, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Voyager", album: strPtr("Bootleg"), playedAt: utc(2024, time.March, 5, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Voyager", album: strPtr("Bootleg"), playedAt: utc(2024, time.March, 6, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Voyager", album: discovery, playedAt: utc(2024, time.March, 7, 8, 0, 0)},
		{artist: "Daft Punk", trackTitle: "Voyager", album: alive, playedAt: utc(2024, time.March, 8, 8, 0, 0)},
	})
	insertAlbumArt(t, ctx, tx, "Daft Punk", "Bootleg", nil, nil, nil)
	insertAlbumArt(t, ctx, tx, "Daft Punk", "Discovery", strPtr("https://img.test/discovery.jpg"), nil, nil)
	insertAlbumArt(t, ctx, tx, "Daft Punk", "Alive 2007", strPtr("https://img.test/alive.jpg"), nil, nil)

	april := utcScope(userID)
	since := utc(2024, time.April, 1, 0, 0, 0)
	april.Since = &since

	cases := []struct {
		name  string
		scope Scope
		album *string
		want  []TrackCount
	}{
		{"all time", utcScope(userID), nil, []TrackCount{
			{Track: "Aerodynamic", Artist: "Daft Punk", Count: 4, ImageURL: strPtr("https://img.test/discovery.jpg")},
			// Most played on an album without art, then a tie that the album name decides.
			{Track: "Voyager", Artist: "Daft Punk", Count: 4, ImageURL: strPtr("https://img.test/alive.jpg")},
			{Track: "Storm", Artist: "Daft Punk", Count: 1},
		}},
		{"time range", april, nil, []TrackCount{
			{Track: "Aerodynamic", Artist: "Daft Punk", Count: 1, ImageURL: strPtr("https://img.test/alive.jpg")},
		}},
		{"album filter", utcScope(userID), alive, []TrackCount{
			{Track: "Aerodynamic", Artist: "Daft Punk", Count: 1, ImageURL: strPtr("https://img.test/alive.jpg")},
			{Track: "Voyager", Artist: "Daft Punk", Count: 1, ImageURL: strPtr("https://img.test/alive.jpg")},
		}},
	}
	for _, c := range cases {
		rows, err := TopTracks(ctx, tx, c.scope, 10, nil, c.album, nil, SortListens)
		if err != nil {
			t.Fatalf("%s: TopTracks: %v", c.name, err)
		}
		if !reflect.DeepEqual(rows, c.want) {
			got, _ := json.Marshal(rows)
			want, _ := json.Marshal(c.want)
			t.Fatalf("%s: got %s, want %s", c.name, got, want)
		}
	}
}

func TestTotalListens(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedBasic(t, ctx, tx)

	n, err := TotalListens(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("TotalListens: %v", err)
	}
	if n != 3 {
		t.Fatalf("got %d, want 3", n)
	}
}

func TestSummaryStatsCountsDistinct(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedBasic(t, ctx, tx)

	got, err := SummaryStats(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("SummaryStats: %v", err)
	}
	want := Summary{
		TotalListens:           3,
		DistinctArtists:        2,
		DistinctTracks:         3,
		DistinctAlbums:         0,
		TotalSeconds:           0,
		UnknownDurationListens: 3,
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSummaryCountsListensWithoutLength(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedBasic(t, ctx, tx)

	_, err := tx.Exec(ctx, `UPDATE listens SET duration_sec = 200 WHERE id = (SELECT id FROM listens WHERE user_id = $1 ORDER BY id LIMIT 1)`, userID)
	if err != nil {
		t.Fatalf("update duration: %v", err)
	}
	got, err := SummaryStats(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("SummaryStats: %v", err)
	}
	if got.TotalSeconds != 200 || got.UnknownDurationListens != 2 {
		t.Fatalf("got (%d, %d), want (200, 2)", got.TotalSeconds, got.UnknownDurationListens)
	}
}

func TestMetricsOverTimePerDay(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "metrics")
	day1 := utc(2024, time.March, 10, 8, 0, 0)
	day2 := utc(2024, time.March, 12, 20, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "X", trackTitle: "t1", playedAt: day1},
		{artist: "Y", trackTitle: "t2", playedAt: day1},
		{artist: "X", trackTitle: "t3", playedAt: day2},
	})

	rows, err := MetricsOverTime(ctx, tx, utcScope(userID), "day", nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("MetricsOverTime: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len=%d, want 2", len(rows))
	}
	if rows[0].Listens != 2 || rows[0].Artists != 2 || rows[1].Listens != 1 || !(rows[0].Period < rows[1].Period) {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if rows[0].Period != "2024-03-10T00:00:00" || rows[1].Period != "2024-03-12T00:00:00" {
		t.Fatalf("unexpected periods: %q, %q", rows[0].Period, rows[1].Period)
	}
}

func TestListeningClockBucketsByHour(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedBasic(t, ctx, tx)

	clock, err := ListeningClock(ctx, tx, utcScope(userID), nil, nil, nil)
	if err != nil {
		t.Fatalf("ListeningClock: %v", err)
	}
	if len(clock) != 24 || clock[0] != 3 {
		t.Fatalf("got len=%d clock[0]=%d", len(clock), clock[0])
	}
}

func TestTopArtistsIsolatedPerUser(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	seedBasic(t, ctx, tx)
	bobID := addUser(t, ctx, tx, "bob")

	rows, err := TopArtists(ctx, tx, utcScope(bobID), 10, nil, SortListens)
	if err != nil {
		t.Fatalf("TopArtists: %v", err)
	}
	if len(rows) != 0 || rows == nil {
		t.Fatalf("got %#v, want non-nil empty slice", rows)
	}
	raw, _ := json.Marshal(rows)
	if string(raw) != "[]" {
		t.Fatalf("json=%s, want []", raw)
	}
}

func TestListeningWeekdayBucketsByISOWeekday(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "carol")
	monday := utc(2024, time.June, 17, 12, 0, 0)
	wednesday := utc(2024, time.June, 19, 9, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "mon1", playedAt: monday},
		{artist: "A", trackTitle: "mon2", playedAt: monday},
		{artist: "A", trackTitle: "wed1", playedAt: wednesday},
	})

	res, err := ListeningWeekday(ctx, tx, utcScope(userID), nil, nil, nil)
	if err != nil {
		t.Fatalf("ListeningWeekday: %v", err)
	}
	want := []int{2, 0, 1, 0, 0, 0, 0}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %v, want %v", res, want)
	}
}

func TestListensOverTimeBucketsByDay(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "dave")
	day1 := utc(2024, time.March, 10, 8, 0, 0)
	day2 := utc(2024, time.March, 12, 20, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "X", trackTitle: "t1", playedAt: day1},
		{artist: "X", trackTitle: "t2", playedAt: day1},
		{artist: "X", trackTitle: "t3", playedAt: day2},
	})

	res, err := ListensOverTime(ctx, tx, utcScope(userID), "day")
	if err != nil {
		t.Fatalf("ListensOverTime: %v", err)
	}
	want := []HistoryPoint{
		{Period: "2024-03-10T00:00:00", Count: 2},
		{Period: "2024-03-12T00:00:00", Count: 1},
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestTopAlbumsSplitSameNameByArtist(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGreatestHits(t, ctx, tx)

	rows, err := TopAlbums(ctx, tx, utcScope(userID), 10, nil, nil, nil, SortListens)
	if err != nil {
		t.Fatalf("TopAlbums: %v", err)
	}
	want := []AlbumCount{
		{Album: strPtr("Greatest Hits"), Artist: "A", Count: 2, Seconds: 0, ImageURL: nil},
		{Album: strPtr("Greatest Hits"), Artist: "B", Count: 1, Seconds: 0, ImageURL: nil},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}

func TestDistinctAlbumsCountsArtistAlbumPairs(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := seedGreatestHits(t, ctx, tx)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "C", trackTitle: "n", album: nil, playedAt: time.Unix(259200, 0).UTC()},
	})

	s, err := SummaryStats(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("SummaryStats: %v", err)
	}
	if s.DistinctAlbums != 2 {
		t.Fatalf("distinct_albums=%d, want 2", s.DistinctAlbums)
	}
	buckets, err := MetricsOverTime(ctx, tx, utcScope(userID), "month", nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("MetricsOverTime: %v", err)
	}
	sumAlbums := 0
	for _, b := range buckets {
		sumAlbums += b.Albums
	}
	if sumAlbums != 2 {
		t.Fatalf("sum albums=%d, want 2", sumAlbums)
	}
}

func TestUnknownAlbumRowsSplitByArtist(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "x", album: nil, playedAt: time.Unix(0, 0).UTC()},
		{artist: "A", trackTitle: "y", album: nil, playedAt: time.Unix(86400, 0).UTC()},
		{artist: "B", trackTitle: "z", album: nil, playedAt: time.Unix(172800, 0).UTC()},
	})

	rows, err := TopAlbums(ctx, tx, utcScope(userID), 10, nil, nil, nil, SortListens)
	if err != nil {
		t.Fatalf("TopAlbums: %v", err)
	}
	want := []AlbumCount{
		{Album: nil, Artist: "A", Count: 2, Seconds: 0, ImageURL: nil},
		{Album: nil, Artist: "B", Count: 1, Seconds: 0, ImageURL: nil},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}

func TestTopAlbumsCarryCover(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "x", album: strPtr("One"), playedAt: time.Unix(0, 0).UTC()},
		{artist: "A", trackTitle: "y", album: strPtr("Two"), playedAt: time.Unix(86400, 0).UTC()},
	})
	insertAlbumArt(t, ctx, tx, "A", "One", strPtr("https://img/one.jpg"), nil, nil)

	rows, err := TopAlbums(ctx, tx, utcScope(userID), 10, nil, nil, nil, SortListens)
	if err != nil {
		t.Fatalf("TopAlbums: %v", err)
	}
	got := map[string]*string{}
	for _, r := range rows {
		got[*r.Album] = r.ImageURL
	}
	if got["One"] == nil || *got["One"] != "https://img/one.jpg" || got["Two"] != nil {
		t.Fatalf("unexpected covers: %+v", rows)
	}
}

func TestTopArtistCoverIsMostListenedAlbumInScope(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "x1", album: strPtr("X"), playedAt: time.Unix(0, 0).UTC()},
		{artist: "A", trackTitle: "x2", album: strPtr("X"), playedAt: time.Unix(86400, 0).UTC()},
		{artist: "A", trackTitle: "x3", album: strPtr("X"), playedAt: time.Unix(172800, 0).UTC()},
		{artist: "A", trackTitle: "y1", album: strPtr("Y"), playedAt: time.Unix(259200, 0).UTC()},
		{artist: "A", trackTitle: "y2", album: strPtr("Y"), playedAt: time.Unix(345600, 0).UTC()},
	})
	insertAlbumArt(t, ctx, tx, "A", "X", strPtr("https://img/x.jpg"), nil, nil)
	insertAlbumArt(t, ctx, tx, "A", "Y", strPtr("https://img/y.jpg"), nil, nil)

	overall, err := TopArtists(ctx, tx, utcScope(userID), 10, nil, SortListens)
	if err != nil {
		t.Fatalf("TopArtists overall: %v", err)
	}
	if len(overall) != 1 || overall[0].Count != 5 || *overall[0].ImageURL != "https://img/x.jpg" {
		t.Fatalf("overall=%+v", overall)
	}

	since := time.Unix(259200, 0).UTC()
	ranged, err := TopArtists(ctx, tx, Scope{UserID: userID, TZ: "UTC", Since: &since}, 10, nil, SortListens)
	if err != nil {
		t.Fatalf("TopArtists ranged: %v", err)
	}
	if len(ranged) != 1 || ranged[0].Count != 2 || *ranged[0].ImageURL != "https://img/y.jpg" {
		t.Fatalf("ranged=%+v", ranged)
	}
}

func TestTopArtistCoverTieBreaksByAlbumName(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "b", album: strPtr("Beta"), playedAt: time.Unix(0, 0).UTC()},
		{artist: "A", trackTitle: "a", album: strPtr("Alpha"), playedAt: time.Unix(86400, 0).UTC()},
	})
	insertAlbumArt(t, ctx, tx, "A", "Alpha", strPtr("https://img/alpha.jpg"), nil, nil)
	insertAlbumArt(t, ctx, tx, "A", "Beta", strPtr("https://img/beta.jpg"), nil, nil)

	rows, err := TopArtists(ctx, tx, utcScope(userID), 10, nil, SortListens)
	if err != nil {
		t.Fatalf("TopArtists: %v", err)
	}
	if rows[0].ImageURL == nil || *rows[0].ImageURL != "https://img/alpha.jpg" {
		t.Fatalf("got %+v", rows[0])
	}
}

func TestRecentListensCarryCover(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "x", album: strPtr("One"), playedAt: time.Unix(0, 0).UTC()},
		{artist: "B", trackTitle: "y", album: nil, playedAt: time.Unix(86400, 0).UTC()},
	})
	insertAlbumArt(t, ctx, tx, "A", "One", strPtr("https://img/one.jpg"), nil, nil)

	rows, err := RecentListens(ctx, tx, utcScope(userID), RecentFilter{})
	if err != nil {
		t.Fatalf("RecentListens: %v", err)
	}
	if len(rows) != 2 || rows[0].Track != "y" || rows[0].ImageURL != nil || rows[1].Track != "x" || *rows[1].ImageURL != "https://img/one.jpg" {
		t.Fatalf("got %+v", rows)
	}
}

func TestMissingCoverIsNull(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "x", album: strPtr("One"), playedAt: time.Unix(0, 0).UTC()},
	})
	insertAlbumArt(t, ctx, tx, "A", "One", nil, nil, nil)

	artists, _ := TopArtists(ctx, tx, utcScope(userID), 20, nil, SortListens)
	albums, _ := TopAlbums(ctx, tx, utcScope(userID), 20, nil, nil, nil, SortListens)
	recent, _ := RecentListens(ctx, tx, utcScope(userID), RecentFilter{})
	if artists[0].ImageURL != nil || albums[0].ImageURL != nil || recent[0].ImageURL != nil {
		t.Fatalf("expected nil image_url")
	}
}

func TestRecentListensCarryOwnerOffset(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.July, 10, 23, 30, 0)},
	})

	rows, err := RecentListens(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"}, RecentFilter{})
	if err != nil {
		t.Fatalf("RecentListens: %v", err)
	}
	if rows[0].PlayedAt != "2024-07-11T01:30:00+02:00" {
		t.Fatalf("got %q", rows[0].PlayedAt)
	}
}

func TestHourWeekdayGridUsesLocalWeekdayAndHour(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "grid")
	sundayLate := utc(2024, time.June, 16, 23, 30, 0)
	mondayNoon := utc(2024, time.June, 17, 12, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "late", playedAt: sundayLate},
		{artist: "A", trackTitle: "noon1", playedAt: mondayNoon},
		{artist: "A", trackTitle: "noon2", playedAt: mondayNoon.Add(5 * time.Minute)},
	})

	gridUTC, err := ListeningHourWeekday(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("ListeningHourWeekday UTC: %v", err)
	}
	if len(gridUTC) != 7 || gridUTC[6][23] != 1 || gridUTC[0][12] != 2 {
		t.Fatalf("unexpected UTC grid")
	}

	gridBerlin, err := ListeningHourWeekday(ctx, tx, Scope{UserID: userID, TZ: "Europe/Berlin"})
	if err != nil {
		t.Fatalf("ListeningHourWeekday Berlin: %v", err)
	}
	if gridBerlin[0][1] != 1 || gridBerlin[0][14] != 2 {
		t.Fatalf("unexpected Berlin grid: [0][1]=%d [0][14]=%d", gridBerlin[0][1], gridBerlin[0][14])
	}
}

func TestHourWeekdayGridIsAllZeroWithoutListens(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "empty")

	grid, err := ListeningHourWeekday(ctx, tx, utcScope(userID))
	if err != nil {
		t.Fatalf("ListeningHourWeekday: %v", err)
	}
	if len(grid) != 7 {
		t.Fatalf("len=%d, want 7", len(grid))
	}
	for _, row := range grid {
		if len(row) != 24 {
			t.Fatalf("row len=%d, want 24", len(row))
		}
		for _, c := range row {
			if c != 0 {
				t.Fatalf("expected 0, got %d", c)
			}
		}
	}
}

func TestRecentCursorPaginationBreaksTimestampTies(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "cursor_u")
	tie := utc(2025, time.June, 1, 12, 0, 0)
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "first", playedAt: utc(2025, time.June, 1, 11, 0, 0)},
		{artist: "A", trackTitle: "tie-1", playedAt: tie},
		{artist: "A", trackTitle: "tie-2", playedAt: tie},
		{artist: "A", trackTitle: "latest", playedAt: utc(2025, time.June, 1, 13, 0, 0)},
	})

	scope := utcScope(userID)
	page1, err := RecentListens(ctx, tx, scope, RecentFilter{Limit: 2})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) != 2 || page1[0].Track != "latest" {
		t.Fatalf("page1=%+v", page1)
	}
	cursor := page1[len(page1)-1]
	beforeAt, err := time.Parse(time.RFC3339, cursor.PlayedAt)
	if err != nil {
		t.Fatalf("parse played_at: %v", err)
	}
	page2, err := RecentListens(ctx, tx, scope, RecentFilter{
		Limit:          2,
		BeforePlayedAt: &beforeAt,
		BeforeID:       &cursor.ID,
	})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range append(page1, page2...) {
		seen[r.Track] = true
	}
	if len(seen) != 4 {
		t.Fatalf("seen=%v, want 4 distinct tracks", seen)
	}
}

func TestRecentFiltersBySourceAndEscapedQuery(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "filter_u")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "100% Pure", album: strPtr("Discovery"), playedAt: utc(2025, time.June, 1, 12, 0, 0), source: "spotify", durationSec: intPtr(210)},
		{artist: "Daft Punk", trackTitle: "1000 Miles", album: strPtr("Discovery"), playedAt: utc(2025, time.June, 1, 12, 5, 0), source: "lastfm", durationSec: intPtr(180)},
		{artist: "Kavinsky", trackTitle: "Nightcall", album: strPtr("OutRun"), playedAt: utc(2025, time.June, 1, 12, 10, 0), source: "listenbrainz", durationSec: intPtr(258)},
	})

	scope := utcScope(userID)
	sp, err := RecentListens(ctx, tx, scope, RecentFilter{Source: strPtr("spotify")})
	if err != nil || len(sp) != 1 || sp[0].Track != "100% Pure" || sp[0].Source != "spotify" || *sp[0].DurationSec != 210 {
		t.Fatalf("spotify filter: err=%v rows=%+v", err, sp)
	}

	pct, err := RecentListens(ctx, tx, scope, RecentFilter{Query: strPtr("100%")})
	if err != nil || len(pct) != 1 || pct[0].Track != "100% Pure" {
		t.Fatalf("percent filter: err=%v rows=%+v", err, pct)
	}

	alb, err := RecentListens(ctx, tx, scope, RecentFilter{Query: strPtr("outrun")})
	if err != nil || len(alb) != 1 || alb[0].Track != "Nightcall" {
		t.Fatalf("album filter: err=%v rows=%+v", err, alb)
	}
}

func TestSortByTimeRanksLongerTracksArtistsAlbumsGenres(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "time_u")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "ShortArtist", trackTitle: "Jingle", album: strPtr("Mini"), playedAt: utc(2025, time.February, 1, 10, 0, 0), durationSec: intPtr(60)},
		{artist: "ShortArtist", trackTitle: "Jingle", album: strPtr("Mini"), playedAt: utc(2025, time.February, 1, 10, 5, 0), durationSec: intPtr(60)},
		{artist: "ShortArtist", trackTitle: "Jingle", album: strPtr("Mini"), playedAt: utc(2025, time.February, 1, 10, 10, 0), durationSec: intPtr(60)},
		{artist: "LongArtist", trackTitle: "Symphony", album: strPtr("Opus"), playedAt: utc(2025, time.February, 2, 10, 0, 0), durationSec: intPtr(1200)},
	})
	insertArtistTags(t, ctx, tx, "ShortArtist", []string{"pop"})
	insertArtistTags(t, ctx, tx, "LongArtist", []string{"post-rock"})

	scope := utcScope(userID)
	byListens, err := TopArtists(ctx, tx, scope, 20, nil, SortListens)
	if err != nil || byListens[0].Artist != "ShortArtist" || byListens[1].Artist != "LongArtist" {
		t.Fatalf("byListens: %v %+v", err, byListens)
	}
	byTime, err := TopArtists(ctx, tx, scope, 20, nil, SortTime)
	if err != nil || byTime[0].Artist != "LongArtist" || byTime[0].Seconds != 1200 || byTime[1].Seconds != 180 {
		t.Fatalf("byTime: %v %+v", err, byTime)
	}

	tracksTime, err := TopTracks(ctx, tx, scope, 20, nil, nil, nil, SortTime)
	if err != nil || tracksTime[0].Track != "Symphony" || tracksTime[0].Seconds != 1200 {
		t.Fatalf("tracksTime: %v %+v", err, tracksTime)
	}

	albumsTime, err := TopAlbums(ctx, tx, scope, 20, nil, nil, nil, SortTime)
	if err != nil || *albumsTime[0].Album != "Opus" || albumsTime[0].Seconds != 1200 {
		t.Fatalf("albumsTime: %v %+v", err, albumsTime)
	}

	genresTime, err := Genres(ctx, tx, scope, 20, SortTime)
	if err != nil || genresTime.Genres[0].Genre != "post-rock" || genresTime.Genres[0].Seconds != 1200 || genresTime.Genres[1].Seconds != 180 {
		t.Fatalf("genresTime: %v %+v", err, genresTime)
	}
}
