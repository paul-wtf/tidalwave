package stats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

var albumRunStart = utc(2024, time.June, 1, 20, 0, 0)

func playAlbum(artist string, album *string, start time.Time, tracks int, every time.Duration, prefix string) []listenSeed {
	if every == 0 {
		every = 4 * time.Minute
	}
	if prefix == "" {
		prefix = "t"
	}
	rows := make([]listenSeed, tracks)
	for i := 0; i < tracks; i++ {
		rows[i] = listenSeed{
			artist:     artist,
			trackTitle: prefix + itoa(i),
			album:      album,
			playedAt:   start.Add(time.Duration(i) * every),
		}
	}
	return rows
}

func playNamed(artist string, album *string, start time.Time, names []string) []listenSeed {
	rows := make([]listenSeed, len(names))
	for i, name := range names {
		rows[i] = listenSeed{
			artist:     artist,
			trackTitle: name,
			album:      album,
			playedAt:   start.Add(time.Duration(i) * 4 * time.Minute),
		}
	}
	return rows
}

func TestAlbumRunsHeuristicConstants(t *testing.T) {
	if RunMinTracks != 6 || RunMaxGap != 10*time.Minute {
		t.Fatalf("got (%d, %v), want (6, 10m)", RunMinTracks, RunMaxGap)
	}
}

func TestSixDifferentTracksInARowAreARunAndFiveAreNot(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	var rows []listenSeed
	rows = append(rows, playAlbum("Daft Punk", strPtr("Discovery"), albumRunStart, 6, 0, "")...)
	rows = append(rows, playAlbum("Kavinsky", strPtr("OutRun"), albumRunStart.Add(24*time.Hour), 5, 0, "")...)
	insertListens(t, ctx, tx, userID, rows)
	if _, err := tx.Exec(ctx, `UPDATE listens SET duration_sec = 200 WHERE user_id = $1 AND artist = 'Daft Punk'`, userID); err != nil {
		t.Fatalf("update duration: %v", err)
	}
	insertAlbumArt(t, ctx, tx, "Daft Punk", "Discovery", strPtr("https://img/d.jpg"), nil, nil)

	res, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns: %v", err)
	}
	want := AlbumRunsResult{
		Total: 1,
		Runs: []AlbumRun{
			{
				Artist:    "Daft Punk",
				Album:     "Discovery",
				StartedAt: ISOFormat(albumRunStart),
				Tracks:    6,
				Listens:   6,
				Seconds:   1200,
				ImageURL:  strPtr("https://img/d.jpg"),
			},
		},
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestRepeatedTrackDoesNotCountTwice(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	insertListens(t, ctx, tx, userID, playNamed("A", strPtr("Album"), albumRunStart, []string{"a", "b", "c", "d", "e", "a2"}))
	if _, err := tx.Exec(ctx, `UPDATE listens SET track_title = 'a' WHERE user_id = $1 AND track_title = 'a2'`, userID); err != nil {
		t.Fatalf("update track_title: %v", err)
	}
	res, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns: %v", err)
	}
	if res.Total != 0 {
		t.Fatalf("Total = %d, want 0", res.Total)
	}
}

func TestPauseOfMoreThanTenMinutesEndsRun(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	var rows []listenSeed
	rows = append(rows, playAlbum("A", strPtr("Album"), albumRunStart, 3, 0, "t")...)
	rows = append(rows, playAlbum("A", strPtr("Album"), albumRunStart.Add(18*time.Minute), 3, 0, "u")...)
	rows = append(rows, playAlbum("B", strPtr("Other"), albumRunStart.Add(24*time.Hour), 3, 0, "t")...)
	rows = append(rows, playAlbum("B", strPtr("Other"), albumRunStart.Add(24*time.Hour+18*time.Minute+time.Second), 3, 0, "u")...)
	insertListens(t, ctx, tx, userID, rows)

	res, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns: %v", err)
	}
	if len(res.Runs) != 1 || res.Runs[0].Album != "Album" || res.Runs[0].Tracks != 6 {
		t.Fatalf("Runs = %+v", res.Runs)
	}
}

func TestPauseIsMeasuredFromEndOfPreviousTrack(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	var rows []listenSeed
	rows = append(rows, playAlbum("Long", strPtr("Epics"), albumRunStart, 6, 15*time.Minute, "t")...)
	rows = append(rows, playAlbum("Unknown", strPtr("Lengths"), albumRunStart.Add(24*time.Hour), 6, 15*time.Minute, "t")...)
	insertListens(t, ctx, tx, userID, rows)
	if _, err := tx.Exec(ctx, `UPDATE listens SET duration_sec = 900 WHERE user_id = $1 AND artist = 'Long'`, userID); err != nil {
		t.Fatalf("update duration: %v", err)
	}

	res, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns: %v", err)
	}
	if len(res.Runs) != 1 || res.Runs[0].Album != "Epics" {
		t.Fatalf("Runs = %+v", res.Runs)
	}
}

func TestAnotherAlbumInBetweenEndsRun(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	var rows []listenSeed
	rows = append(rows, playAlbum("A", strPtr("Album"), albumRunStart, 3, 0, "t")...)
	rows = append(rows, listenSeed{artist: "B", trackTitle: "x", album: strPtr("Else"), playedAt: albumRunStart.Add(12 * time.Minute)})
	rows = append(rows, playAlbum("A", strPtr("Album"), albumRunStart.Add(16*time.Minute), 3, 0, "u")...)
	rows = append(rows, playAlbum("C", strPtr("Same name"), albumRunStart.Add(24*time.Hour), 3, 0, "t")...)
	rows = append(rows, playAlbum("D", strPtr("Same name"), albumRunStart.Add(24*time.Hour+12*time.Minute), 3, 0, "u")...)
	rows = append(rows, playAlbum("E", nil, albumRunStart.Add(48*time.Hour), 8, 0, "t")...)
	insertListens(t, ctx, tx, userID, rows)

	res, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns: %v", err)
	}
	want := AlbumRunsResult{Total: 0, Runs: []AlbumRun{}}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestRunsNewestFirstWithLimitFilterAndRange(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")
	otherID := addUser(t, ctx, tx, "bob")

	var rows []listenSeed
	rows = append(rows, playAlbum("A", strPtr("One"), albumRunStart, 6, 0, "t")...)
	rows = append(rows, playAlbum("A", strPtr("One"), albumRunStart.Add(48*time.Hour), 7, 0, "t")...)
	rows = append(rows, playAlbum("B", strPtr("Two"), albumRunStart.Add(96*time.Hour), 6, 0, "t")...)
	insertListens(t, ctx, tx, userID, rows)
	insertListens(t, ctx, tx, otherID, playAlbum("Z", strPtr("Theirs"), albumRunStart, 6, 0, "t"))

	everything, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns all: %v", err)
	}
	if len(everything.Runs) != 3 ||
		everything.Runs[0].Album != "Two" || everything.Runs[0].Tracks != 6 ||
		everything.Runs[1].Album != "One" || everything.Runs[1].Tracks != 7 ||
		everything.Runs[2].Album != "One" || everything.Runs[2].Tracks != 6 {
		t.Fatalf("everything = %+v", everything)
	}

	limited, err := AlbumRuns(ctx, tx, utcScope(userID), 1, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns limited: %v", err)
	}
	if limited.Total != 3 || len(limited.Runs) != 1 || limited.Runs[0].Album != "Two" {
		t.Fatalf("limited = %+v", limited)
	}

	one, err := AlbumRuns(ctx, tx, utcScope(userID), 20, strPtr("A"), strPtr("One"))
	if err != nil {
		t.Fatalf("AlbumRuns filtered: %v", err)
	}
	if one.Total != 2 || len(one.Runs) != 2 || one.Runs[0].Tracks != 7 || one.Runs[1].Tracks != 6 {
		t.Fatalf("one = %+v", one)
	}

	ranged, err := AlbumRuns(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(albumRunStart.Add(24 * time.Hour)),
		Until: timePtr(albumRunStart.Add(72 * time.Hour)),
	}, 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns ranged: %v", err)
	}
	if len(ranged.Runs) != 1 || ranged.Runs[0].Album != "One" || ranged.Runs[0].Tracks != 7 {
		t.Fatalf("ranged = %+v", ranged)
	}

	cut, err := AlbumRuns(ctx, tx, Scope{
		UserID: userID, TZ: "UTC",
		Since: timePtr(albumRunStart.Add(6 * time.Minute)),
	}, 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns cut: %v", err)
	}
	if len(cut.Runs) != 2 || cut.Runs[0].Tracks != 6 || cut.Runs[1].Tracks != 7 {
		t.Fatalf("cut = %+v", cut)
	}
}

func TestKnownAlbumTrackCountScalesRunThreshold(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	var rows []listenSeed
	rows = append(rows, playAlbum("EP Artist", strPtr("Short EP"), albumRunStart, 4, 0, "t")...)
	rows = append(rows, playAlbum("Double Artist", strPtr("Long Album"), albumRunStart.Add(24*time.Hour), 6, 0, "t")...)
	rows = append(rows, playAlbum("Double Artist", strPtr("Long Album"), albumRunStart.Add(48*time.Hour), 20, 0, "t")...)
	rows = append(rows, playAlbum("Single Artist", strPtr("Two Track Single"), albumRunStart.Add(72*time.Hour), 2, 0, "t")...)
	insertListens(t, ctx, tx, userID, rows)

	insertAlbumArt(t, ctx, tx, "EP Artist", "Short EP", nil, nil, intPtr(4))
	insertAlbumArt(t, ctx, tx, "Double Artist", "Long Album", nil, nil, intPtr(25))
	insertAlbumArt(t, ctx, tx, "Single Artist", "Two Track Single", nil, nil, intPtr(2))

	res, err := AlbumRuns(ctx, tx, utcScope(userID), 20, nil, nil)
	if err != nil {
		t.Fatalf("AlbumRuns: %v", err)
	}
	if len(res.Runs) != 2 ||
		res.Runs[0].Album != "Long Album" || res.Runs[0].Tracks != 20 ||
		res.Runs[1].Album != "Short EP" || res.Runs[1].Tracks != 4 {
		t.Fatalf("Runs = %+v", res.Runs)
	}
}
