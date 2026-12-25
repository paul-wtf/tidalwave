package stats

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestArtistDetailCountsRangeButFirstListenAllTime(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.June, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.September, 1, 0, 0, 0)},
	})

	scope := Scope{
		UserID: userID,
		TZ:     "UTC",
		Since:  timePtr(utc(2024, time.May, 1, 0, 0, 0)),
		Until:  timePtr(utc(2024, time.July, 1, 0, 0, 0)),
	}
	d, err := GetArtistDetail(ctx, tx, scope, "A")
	if err != nil {
		t.Fatalf("GetArtistDetail: %v", err)
	}
	if d.Listens != 1 || *d.Rank != 1 || d.FirstListen != "2024-01-01T00:00:00+00:00" || d.LastListen != "2024-09-01T00:00:00+00:00" {
		t.Fatalf("got %+v", d)
	}
}

func TestDetailsCountListensWithoutALength(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("R"), playedAt: utc(2024, time.January, 1, 0, 0, 0), durationSec: intPtr(200)},
		{artist: "A", trackTitle: "t", album: strPtr("R"), playedAt: utc(2024, time.February, 1, 0, 0, 0)},
	})

	scope := utcScope(userID)
	ad, err := GetArtistDetail(ctx, tx, scope, "A")
	if err != nil || ad.Seconds != 200 || ad.UnknownDurationListens != 1 {
		t.Fatalf("artist: %v %+v", err, ad)
	}
	ald, err := GetAlbumDetail(ctx, tx, scope, "A", "R")
	if err != nil || ald.Seconds != 200 || ald.UnknownDurationListens != 1 {
		t.Fatalf("album: %v %+v", err, ald)
	}
	td, err := GetTrackDetail(ctx, tx, scope, "A", "t")
	if err != nil || td.Seconds != 200 || td.UnknownDurationListens != 1 {
		t.Fatalf("track: %v %+v", err, td)
	}
}

func TestArtistDetailRankMatchesTopList(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	counts := []struct {
		artist string
		n      int
	}{{"B", 3}, {"A", 2}, {"C", 2}, {"D", 1}}
	var rows []listenSeed
	for _, c := range counts {
		for i := 0; i < c.n; i++ {
			rows = append(rows, listenSeed{
				artist:     c.artist,
				trackTitle: "t" + string(rune('0'+i)),
				playedAt:   utc(2024, time.January, i+1, 0, 0, 0),
			})
		}
	}
	insertListens(t, ctx, tx, userID, rows)

	scope := utcScope(userID)
	top, err := TopArtists(ctx, tx, scope, 10, nil, SortListens)
	if err != nil {
		t.Fatalf("TopArtists: %v", err)
	}
	for i, r := range top {
		d, err := GetArtistDetail(ctx, tx, scope, r.Artist)
		if err != nil || d.Rank == nil || *d.Rank != i+1 {
			t.Fatalf("artist %q: rank=%v want %d (err=%v)", r.Artist, d.Rank, i+1, err)
		}
	}
}

func TestArtistWithListensOnlyOutsideRangeHasZeroCounts(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
	})

	scope := Scope{UserID: userID, TZ: "UTC", Since: timePtr(utc(2025, time.January, 1, 0, 0, 0))}
	d, err := GetArtistDetail(ctx, tx, scope, "A")
	if err != nil {
		t.Fatalf("GetArtistDetail: %v", err)
	}
	if d.Listens != 0 || d.Seconds != 0 || d.Rank != nil || d.FirstListen != "2024-01-01T00:00:00+00:00" {
		t.Fatalf("got %+v", d)
	}
	raw, _ := json.Marshal(d)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if v, ok := m["rank"]; !ok || v != nil {
		t.Fatalf("expected explicit null rank in JSON, got %s", raw)
	}
	if v, ok := m["tags"].([]any); !ok || len(v) != 0 {
		t.Fatalf("expected empty tags array in JSON, got %s", raw)
	}
}

func TestDetailFirstListenClampedToShare(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Al"), playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Al"), playedAt: utc(2024, time.June, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Al"), playedAt: utc(2024, time.December, 1, 0, 0, 0)},
		{artist: "Hidden", trackTitle: "h", album: strPtr("HA"), playedAt: utc(2024, time.January, 1, 0, 0, 0)},
	})

	floor := utc(2024, time.March, 1, 0, 0, 0)
	ceiling := utc(2024, time.September, 1, 0, 0, 0)
	scope := Scope{UserID: userID, TZ: "UTC", Since: &floor, Until: &ceiling, Floor: &floor, Ceiling: &ceiling, Shared: true}
	june := "2024-06-01T00:00:00+00:00"

	ad, _ := GetArtistDetail(ctx, tx, scope, "A")
	ald, _ := GetAlbumDetail(ctx, tx, scope, "A", "Al")
	td, _ := GetTrackDetail(ctx, tx, scope, "A", "t")
	if ad.FirstListen != june || ad.LastListen != june || ad.Listens != 1 {
		t.Fatalf("artist: %+v", ad)
	}
	if ald.FirstListen != june || ald.LastListen != june || ald.Listens != 1 {
		t.Fatalf("album: %+v", ald)
	}
	if td.FirstListen != june || td.LastListen != june || td.Listens != 1 {
		t.Fatalf("track: %+v", td)
	}
	hidden, err := GetArtistDetail(ctx, tx, scope, "Hidden")
	if err != nil || hidden != nil {
		t.Fatalf("expected nil for Hidden, got %+v err=%v", hidden, err)
	}
}

func TestTrackDetailAlbumIsMostListened(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Single"), playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Compilation"), playedAt: utc(2024, time.January, 2, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Compilation"), playedAt: utc(2024, time.January, 3, 0, 0, 0)},
		{artist: "A", trackTitle: "u", album: nil, playedAt: utc(2024, time.January, 4, 0, 0, 0)},
	})
	insertAlbumArt(t, ctx, tx, "A", "Compilation", strPtr("http://img/c"), nil, nil)

	d, err := GetTrackDetail(ctx, tx, utcScope(userID), "A", "t")
	if err != nil || *d.Album != "Compilation" || *d.ImageURL != "http://img/c" || d.Listens != 3 {
		t.Fatalf("got %+v err=%v", d, err)
	}
	out, err := GetTrackDetail(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(utc(2024, time.January, 1, 12, 0, 0)),
		Until: timePtr(utc(2024, time.January, 2, 12, 0, 0)),
	}, "A", "t")
	if err != nil || *out.Album != "Compilation" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	u, err := GetTrackDetail(ctx, tx, utcScope(userID), "A", "u")
	if err != nil || u.Album != nil {
		t.Fatalf("u=%+v err=%v", u, err)
	}
}

func TestTrackDetailCoverComesFromTheMostPlayedAlbumWithArt(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Bootleg"), playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Bootleg"), playedAt: utc(2024, time.January, 2, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Single"), playedAt: utc(2024, time.January, 3, 0, 0, 0)},
		{artist: "A", trackTitle: "u", album: strPtr("Bootleg"), playedAt: utc(2024, time.January, 4, 0, 0, 0)},
	})
	insertAlbumArt(t, ctx, tx, "A", "Single", strPtr("http://img/s"), nil, nil)

	d, err := GetTrackDetail(ctx, tx, utcScope(userID), "A", "t")
	if err != nil {
		t.Fatalf("GetTrackDetail: %v", err)
	}
	if d.Album == nil || *d.Album != "Bootleg" || d.ImageURL == nil || *d.ImageURL != "http://img/s" {
		t.Fatalf("album=%v image_url=%v, want Bootleg with the Single's art", d.Album, d.ImageURL)
	}
	top, err := TopTracks(ctx, tx, utcScope(userID), 1, nil, nil, nil, SortListens)
	if err != nil || len(top) != 1 || !reflect.DeepEqual(top[0].ImageURL, d.ImageURL) {
		t.Fatalf("top=%+v err=%v, want the track page's cover", top, err)
	}

	u, err := GetTrackDetail(ctx, tx, utcScope(userID), "A", "u")
	if err != nil || u.ImageURL != nil {
		t.Fatalf("u=%+v err=%v, want no cover", u, err)
	}
}

func TestAlbumAndArtistDetailImagesAndMetadata(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Al"), playedAt: utc(2024, time.January, 1, 0, 0, 0), loved: true},
	})
	insertAlbumArt(t, ctx, tx, "A", "Al", strPtr("http://img/al"), nil, intPtr(12))
	insertAlbumYear(t, ctx, tx, "A", "Al", intPtr(1999))
	insertArtistTags(t, ctx, tx, "A", []string{"t1", "t2", "t3", "t4", "t5", "t6"})
	insertTrackDuration(t, ctx, tx, "A", "t", intPtr(245))

	ald, _ := GetAlbumDetail(ctx, tx, utcScope(userID), "A", "Al")
	if *ald.ImageURL != "http://img/al" || *ald.Year != 1999 || *ald.TrackCount != 12 {
		t.Fatalf("album=%+v", ald)
	}
	ad, _ := GetArtistDetail(ctx, tx, utcScope(userID), "A")
	if *ad.ImageURL != "http://img/al" || !reflect.DeepEqual(ad.Tags, []string{"t1", "t2", "t3", "t4", "t5"}) {
		t.Fatalf("artist=%+v", ad)
	}
	td, _ := GetTrackDetail(ctx, tx, utcScope(userID), "A", "t")
	if !td.Loved || *td.DurationSec != 245 {
		t.Fatalf("track=%+v", td)
	}
}

func TestTopTracksFilteredByArtist(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "x", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "B", trackTitle: "x", playedAt: utc(2024, time.January, 2, 0, 0, 0)},
		{artist: "B", trackTitle: "y", playedAt: utc(2024, time.January, 3, 0, 0, 0)},
	})

	rows, err := TopTracks(ctx, tx, utcScope(userID), 20, strPtr("B"), nil, nil, SortListens)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	rows, err = TopTracks(ctx, tx, utcScope(userID), 20, strPtr("B"), nil, strPtr("y"), SortListens)
	if err != nil || len(rows) != 1 || rows[0].Track != "y" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestTrackDetailAlbumPrefersRangeOverAllTime(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Compilation"), playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Compilation"), playedAt: utc(2024, time.January, 2, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Compilation"), playedAt: utc(2024, time.January, 3, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Single"), playedAt: utc(2024, time.February, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Single"), playedAt: utc(2024, time.February, 2, 0, 0, 0)},
	})

	feb := Scope{UserID: userID, TZ: "UTC", Since: timePtr(utc(2024, time.February, 1, 0, 0, 0)), Until: timePtr(utc(2024, time.March, 1, 0, 0, 0))}
	dFeb, _ := GetTrackDetail(ctx, tx, feb, "A", "t")
	dAll, _ := GetTrackDetail(ctx, tx, utcScope(userID), "A", "t")
	if *dFeb.Album != "Single" || *dAll.Album != "Compilation" {
		t.Fatalf("feb=%v all=%v", dFeb.Album, dAll.Album)
	}
}

func TestTrackDetailAlbumFallbackStaysInsideShare(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Outside"), playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Outside"), playedAt: utc(2024, time.January, 2, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Outside"), playedAt: utc(2024, time.January, 3, 0, 0, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("Inside"), playedAt: utc(2024, time.June, 1, 0, 0, 0)},
	})
	insertAlbumArt(t, ctx, tx, "A", "Outside", strPtr("http://img/outside"), nil, nil)
	insertAlbumArt(t, ctx, tx, "A", "Inside", strPtr("http://img/inside"), nil, nil)

	scope := Scope{
		UserID:  userID,
		TZ:      "UTC",
		Since:   timePtr(utc(2024, time.July, 1, 0, 0, 0)),
		Until:   timePtr(utc(2024, time.August, 1, 0, 0, 0)),
		Floor:   timePtr(utc(2024, time.March, 1, 0, 0, 0)),
		Ceiling: timePtr(utc(2024, time.September, 1, 0, 0, 0)),
		Shared:  true,
	}
	d, err := GetTrackDetail(ctx, tx, scope, "A", "t")
	if err != nil || d.Listens != 0 || *d.Album != "Inside" || *d.ImageURL != "http://img/inside" {
		t.Fatalf("got %+v err=%v", d, err)
	}
}

func TestArtistRankInsideRangeDiffersFromAllTime(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t1", playedAt: utc(2024, time.January, 1, 0, 0, 0)},
		{artist: "A", trackTitle: "t2", playedAt: utc(2024, time.January, 2, 0, 0, 0)},
		{artist: "A", trackTitle: "t3", playedAt: utc(2024, time.January, 3, 0, 0, 0)},
		{artist: "B", trackTitle: "t1", playedAt: utc(2024, time.June, 1, 0, 0, 0)},
		{artist: "B", trackTitle: "t2", playedAt: utc(2024, time.June, 2, 0, 0, 0)},
	})

	allB, _ := GetArtistDetail(ctx, tx, utcScope(userID), "B")
	if *allB.Rank != 2 {
		t.Fatalf("allB.Rank=%v, want 2", allB.Rank)
	}
	june := Scope{UserID: userID, TZ: "UTC", Since: timePtr(utc(2024, time.June, 1, 0, 0, 0)), Until: timePtr(utc(2024, time.July, 1, 0, 0, 0))}
	juneB, _ := GetArtistDetail(ctx, tx, june, "B")
	juneA, _ := GetArtistDetail(ctx, tx, june, "A")
	if *juneB.Rank != 1 || juneA.Rank != nil {
		t.Fatalf("juneB=%v juneA=%v", juneB.Rank, juneA.Rank)
	}
}

func TestDetailInstantsCarryOwnerOffset(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	insertListens(t, ctx, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("X"), playedAt: utc(2024, time.January, 10, 23, 30, 0)},
		{artist: "A", trackTitle: "t", album: strPtr("X"), playedAt: utc(2024, time.July, 10, 23, 30, 0)},
	})

	scope := Scope{UserID: userID, TZ: "Europe/Berlin"}
	ad, _ := GetArtistDetail(ctx, tx, scope, "A")
	ald, _ := GetAlbumDetail(ctx, tx, scope, "A", "X")
	td, _ := GetTrackDetail(ctx, tx, scope, "A", "t")
	for _, pair := range [][2]string{
		{ad.FirstListen, ad.LastListen},
		{ald.FirstListen, ald.LastListen},
		{td.FirstListen, td.LastListen},
	} {
		if pair[0] != "2024-01-11T00:30:00+01:00" || pair[1] != "2024-07-11T01:30:00+02:00" {
			t.Fatalf("got %v", pair)
		}
	}
}
