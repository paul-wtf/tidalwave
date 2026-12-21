package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/musicbrainz"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

var _ ReleaseYearSource = (*musicbrainz.MusicBrainzClient)(nil)

type mbYearCall struct {
	kind string
	mbid string
}

type fakeMusicBrainz struct {
	releases map[string]*int
	tracks   map[string]*int
	errs     map[string]error
	calls    []mbYearCall
}

func (f *fakeMusicBrainz) ReleaseYear(_ context.Context, mbid string) (*int, error) {
	f.calls = append(f.calls, mbYearCall{kind: "release", mbid: mbid})
	if err, ok := f.errs[mbid]; ok {
		return nil, err
	}
	return f.releases[mbid], nil
}

func (f *fakeMusicBrainz) TrackReleaseYear(_ context.Context, mbid string) (*int, error) {
	f.calls = append(f.calls, mbYearCall{kind: "track", mbid: mbid})
	if err, ok := f.errs[mbid]; ok {
		return nil, err
	}
	return f.tracks[mbid], nil
}

func queryAlbumYears(t *testing.T, q db.Querier) map[albumKey]*int {
	t.Helper()
	rows, err := q.Query(context.Background(), `SELECT artist, album, year FROM album_years`)
	if err != nil {
		t.Fatalf("query album_years: %v", err)
	}
	defer rows.Close()
	out := make(map[albumKey]*int)
	for rows.Next() {
		var artist, album string
		var year *int
		if err := rows.Scan(&artist, &album, &year); err != nil {
			t.Fatalf("scan album_years: %v", err)
		}
		out[albumKey{artist: artist, album: album}] = year
	}
	return out
}

func TestYearsComeFromAlbumIDAndUnknownOnesAreRemembered(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0, albumMBID: strPtr("rel-1")},
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 10, albumMBID: strPtr("rel-1")},
		{artist: "B", trackTitle: "t", album: strPtr("Two"), playedAt: 20, albumMBID: strPtr("rel-2")},
		{artist: "C", trackTitle: "t", album: strPtr("No ids"), playedAt: 30},
		{artist: "D", trackTitle: "t", album: nil, playedAt: 40, trackMBID: strPtr("trk-0")},
	})
	client := &fakeMusicBrainz{releases: map[string]*int{"rel-1": intPtr(1998)}}

	written, err := FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	wantRows := map[albumKey]*int{
		{"A", "One"}: intPtr(1998),
		{"B", "Two"}: nil,
	}
	if got := queryAlbumYears(t, tx); !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("rows = %+v, want %+v", got, wantRows)
	}
	sortedCalls := slices.Clone(client.calls)
	slices.SortFunc(sortedCalls, func(a, b mbYearCall) int {
		if a.kind != b.kind {
			if a.kind < b.kind {
				return -1
			}
			return 1
		}
		if a.mbid < b.mbid {
			return -1
		}
		if a.mbid > b.mbid {
			return 1
		}
		return 0
	})
	wantCalls := []mbYearCall{{kind: "release", mbid: "rel-1"}, {kind: "release", mbid: "rel-2"}}
	if !reflect.DeepEqual(sortedCalls, wantCalls) {
		t.Fatalf("calls = %+v, want %+v", sortedCalls, wantCalls)
	}

	written, err = FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if written != 0 {
		t.Fatalf("second written = %d, want 0", written)
	}
	if len(client.calls) != 2 {
		t.Fatalf("total calls = %d, want 2", len(client.calls))
	}
}

func TestMostFrequentAlbumIDIsAsked(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0, albumMBID: strPtr("rare")},
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 10, albumMBID: strPtr("common")},
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 20, albumMBID: strPtr("common")},
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 30},
	})
	client := &fakeMusicBrainz{releases: map[string]*int{"common": intPtr(2001), "rare": intPtr(1990)}}

	if _, err := FillMissingAlbumYears(context.Background(), tx, client, nil); err != nil {
		t.Fatalf("FillMissingAlbumYears: %v", err)
	}
	if !reflect.DeepEqual(client.calls, []mbYearCall{{kind: "release", mbid: "common"}}) {
		t.Fatalf("calls = %+v, want [{release common}]", client.calls)
	}
	wantRows := map[albumKey]*int{{"A", "One"}: intPtr(2001)}
	if got := queryAlbumYears(t, tx); !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("rows = %+v, want %+v", got, wantRows)
	}
}

func TestTrackIDIsFallback(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("Only track ids"), playedAt: 0, trackMBID: strPtr("trk-1")},
		{artist: "B", trackTitle: "t", album: strPtr("Unknown release"), playedAt: 10, albumMBID: strPtr("rel-x"), trackMBID: strPtr("trk-2")},
		{artist: "C", trackTitle: "t", album: strPtr("Nothing found"), playedAt: 20, albumMBID: strPtr("rel-y"), trackMBID: strPtr("trk-3")},
	})
	client := &fakeMusicBrainz{tracks: map[string]*int{"trk-1": intPtr(1977), "trk-2": intPtr(2011)}}

	written, err := FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("FillMissingAlbumYears: %v", err)
	}
	if written != 3 {
		t.Fatalf("written = %d, want 3", written)
	}
	wantRows := map[albumKey]*int{
		{"A", "Only track ids"}:  intPtr(1977),
		{"B", "Unknown release"}: intPtr(2011),
		{"C", "Nothing found"}:   nil,
	}
	if got := queryAlbumYears(t, tx); !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("rows = %+v, want %+v", got, wantRows)
	}
	if slices.Contains(client.calls, mbYearCall{kind: "release", mbid: "trk-1"}) {
		t.Errorf("unexpected release call for trk-1: %+v", client.calls)
	}
}

func TestYearsBudgetLimitsAlbumsPerRun(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	for i := range 4 {
		listens = append(listens, listenSeed{
			artist:     fmt.Sprintf("A%d", i),
			trackTitle: "t",
			album:      strPtr("Album"),
			playedAt:   int64(i),
			albumMBID:  strPtr(fmt.Sprintf("rel-%d", i)),
		})
	}
	seedListens(t, tx, userID, listens)
	client := &fakeMusicBrainz{}

	written, err := FillMissingAlbumYears(context.Background(), tx, client, intPtr(3))
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if written != 3 {
		t.Fatalf("written = %d, want 3", written)
	}
	if got := len(queryAlbumYears(t, tx)); got != 3 {
		t.Fatalf("row count = %d, want 3", got)
	}

	written, err = FillMissingAlbumYears(context.Background(), tx, client, intPtr(0))
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if written != 0 {
		t.Fatalf("second written = %d, want 0", written)
	}
}

func TestYearsFailedLookupWritesNoRowAndIsRetried(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0, albumMBID: strPtr("rel-1")},
		{artist: "B", trackTitle: "t", album: strPtr("Two"), playedAt: 10, albumMBID: strPtr("rel-2")},
	})
	client := &fakeMusicBrainz{
		releases: map[string]*int{"rel-1": intPtr(1998), "rel-2": intPtr(2004)},
		errs:     map[string]error{"rel-1": connectErr("down")},
	}

	written, err := FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if written != 1 {
		t.Fatalf("written = %d, want 1", written)
	}
	wantRows := map[albumKey]*int{{"B", "Two"}: intPtr(2004)}
	if got := queryAlbumYears(t, tx); !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("rows = %+v, want %+v", got, wantRows)
	}

	client.errs = nil
	written, err = FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if written != 1 {
		t.Fatalf("second written = %d, want 1", written)
	}
	got := queryAlbumYears(t, tx)[albumKey{"A", "One"}]
	if got == nil || *got != 1998 {
		t.Fatalf("A/One year = %v, want 1998", got)
	}
}

type recordingHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *recordingHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }
func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}
func (h *recordingHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *recordingHandler) WithGroup(_ string) slog.Handler      { return h }

func TestBusyMusicBrainzSkipsAlbumWithWarning(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 2, albumMBID: strPtr("rel-busy")},
		{artist: "B", trackTitle: "t", album: strPtr("Two"), playedAt: 1, albumMBID: strPtr("rel-ok")},
	})
	client := &fakeMusicBrainz{
		releases: map[string]*int{"rel-ok": intPtr(2001)},
		errs:     map[string]error{"rel-busy": musicbrainz.MusicBrainzBusy},
	}

	rec := &recordingHandler{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	defer slog.SetDefault(prev)

	written, err := FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("FillMissingAlbumYears: %v", err)
	}
	if written != 1 {
		t.Fatalf("written = %d, want 1", written)
	}
	wantRows := map[albumKey]*int{{"B", "Two"}: intPtr(2001)}
	if got := queryAlbumYears(t, tx); !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("rows = %+v, want %+v", got, wantRows)
	}
	for _, r := range rec.records {
		if r.Level >= slog.LevelError {
			t.Errorf("unexpected error log: %s", r.Message)
		}
	}
}

func TestRateLimitingStopsTheRun(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	errs := make(map[string]error)
	for i := range 3 {
		mbid := fmt.Sprintf("rel-%d", i)
		listens = append(listens, listenSeed{
			artist:     fmt.Sprintf("A%d", i),
			trackTitle: "t",
			album:      strPtr("Album"),
			playedAt:   int64(i),
			albumMBID:  strPtr(mbid),
		})
		errs[mbid] = musicbrainz.MusicBrainzRateLimited
	}
	seedListens(t, tx, userID, listens)
	client := &fakeMusicBrainz{errs: errs}

	written, err := FillMissingAlbumYears(context.Background(), tx, client, nil)
	if err != nil {
		t.Fatalf("FillMissingAlbumYears: %v", err)
	}
	if written != 0 {
		t.Fatalf("written = %d, want 0", written)
	}
	if len(client.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(client.calls))
	}
	if got := queryAlbumYears(t, tx); len(got) != 0 {
		t.Fatalf("rows = %+v, want empty", got)
	}
}

func TestYearsBudgetedPickRotatesPastAlbumsThatKeepFailing(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	errs := make(map[string]error)
	for i := range 30 {
		mbid := fmt.Sprintf("bad-%d", i)
		listens = append(listens, listenSeed{
			artist:     "Bad",
			trackTitle: "t",
			album:      strPtr(fmt.Sprintf("Broken %d", i)),
			playedAt:   int64(i),
			albumMBID:  strPtr(mbid),
		})
		errs[mbid] = connectErr("down")
	}
	listens = append(listens, listenSeed{
		artist:     "Good",
		trackTitle: "t",
		album:      strPtr("Fine"),
		playedAt:   100,
		albumMBID:  strPtr("good"),
	})
	seedListens(t, tx, userID, listens)
	client := &fakeMusicBrainz{
		releases: map[string]*int{"good": intPtr(1999)},
		errs:     errs,
	}

	if _, err := tx.Exec(context.Background(), `SELECT setseed(0.42)`); err != nil {
		t.Fatalf("setseed: %v", err)
	}
	found := false
	for range 300 {
		written, err := FillMissingAlbumYears(context.Background(), tx, client, intPtr(3))
		if err != nil {
			t.Fatalf("FillMissingAlbumYears: %v", err)
		}
		if written > 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("the good album was never picked")
	}
}

func TestYearsUseAlbumArtMBIDAndPrioritizeMostListened(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	for i := range 5 {
		listens = append(listens, listenSeed{
			artist:     "Imported",
			trackTitle: "t",
			album:      strPtr("Fav"),
			playedAt:   int64(i * 10),
		})
	}
	listens = append(listens, listenSeed{
		artist:     "Rare",
		trackTitle: "t",
		album:      strPtr("Once"),
		playedAt:   1000,
		albumMBID:  strPtr("rel-rare"),
	})
	seedListens(t, tx, userID, listens)
	_, err := tx.Exec(context.Background(),
		`INSERT INTO album_art (artist, album, mbid) VALUES ('Imported', 'Fav', 'rel-from-cover')`,
	)
	if err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	client := &fakeMusicBrainz{releases: map[string]*int{
		"rel-from-cover": intPtr(2013),
		"rel-rare":       intPtr(2020),
	}}

	written, err := FillMissingAlbumYears(context.Background(), tx, client, intPtr(1))
	if err != nil {
		t.Fatalf("FillMissingAlbumYears: %v", err)
	}
	if written != 1 {
		t.Fatalf("written = %d, want 1", written)
	}
	if !reflect.DeepEqual(client.calls, []mbYearCall{{kind: "release", mbid: "rel-from-cover"}}) {
		t.Fatalf("calls = %+v, want [{release rel-from-cover}]", client.calls)
	}
	wantRows := map[albumKey]*int{{"Imported", "Fav"}: intPtr(2013)}
	if got := queryAlbumYears(t, tx); !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("rows = %+v, want %+v", got, wantRows)
	}
}
