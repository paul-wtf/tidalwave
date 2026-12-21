package ingest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/matching"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

type trackKey struct {
	artist string
	title  string
}

type fakeLengths struct {
	name    string
	lengths map[trackKey]*int
	fail    map[trackKey]error
	asked   []matching.Wanted
}

func (f *fakeLengths) Name() string { return f.name }

func (f *fakeLengths) TrackLength(_ context.Context, wanted matching.Wanted) (*int, error) {
	f.asked = append(f.asked, wanted)
	key := trackKey{artist: wanted.Artist, title: wanted.Title}
	if err, ok := f.fail[key]; ok {
		return nil, err
	}
	return f.lengths[key], nil
}

type listenLengthRow struct {
	artist string
	title  string
	length *int
}

func queryListenLengths(t *testing.T, q db.Querier) []listenLengthRow {
	t.Helper()
	rows, err := q.Query(context.Background(),
		`SELECT artist, track_title, duration_sec FROM listens ORDER BY played_at`,
	)
	if err != nil {
		t.Fatalf("query listens: %v", err)
	}
	defer rows.Close()
	var out []listenLengthRow
	for rows.Next() {
		var r listenLengthRow
		if err := rows.Scan(&r.artist, &r.title, &r.length); err != nil {
			t.Fatalf("scan listen: %v", err)
		}
		out = append(out, r)
	}
	return out
}

type durationCacheEntry struct {
	length *int
	asked  []string
}

func queryDurationCache(t *testing.T, q db.Querier) map[trackKey]durationCacheEntry {
	t.Helper()
	rows, err := q.Query(context.Background(),
		`SELECT artist, track_title, duration_sec, sources_asked FROM track_durations`,
	)
	if err != nil {
		t.Fatalf("query track_durations: %v", err)
	}
	defer rows.Close()
	out := make(map[trackKey]durationCacheEntry)
	for rows.Next() {
		var artist, title string
		var dur *int
		var asked []string
		if err := rows.Scan(&artist, &title, &dur, &asked); err != nil {
			t.Fatalf("scan track_duration: %v", err)
		}
		slices.Sort(asked)
		out[trackKey{artist: artist, title: title}] = durationCacheEntry{length: dur, asked: asked}
	}
	return out
}

func TestFirstSourceWinsAndLaterSourcesSkipResolvedTracks(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "song", playedAt: 0},
		{artist: "A", trackTitle: "song", playedAt: 100},
		{artist: "B", trackTitle: "other", playedAt: 200},
	})
	first := &fakeLengths{name: "musicbrainz", lengths: map[trackKey]*int{{"A", "song"}: intPtr(215)}}
	second := &fakeLengths{name: "deezer", lengths: map[trackKey]*int{
		{"A", "song"}:  intPtr(999),
		{"B", "other"}: intPtr(180),
	}}

	updated, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{first, second}, nil, nil)
	if err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if updated != 3 {
		t.Fatalf("updated = %d, want 3", updated)
	}
	wantLengths := []listenLengthRow{
		{artist: "A", title: "song", length: intPtr(215)},
		{artist: "A", title: "song", length: intPtr(215)},
		{artist: "B", title: "other", length: intPtr(180)},
	}
	if got := queryListenLengths(t, tx); !reflect.DeepEqual(got, wantLengths) {
		t.Fatalf("lengths = %+v, want %+v", got, wantLengths)
	}
	if len(second.asked) != 1 || second.asked[0].Title != "other" {
		t.Fatalf("second.asked = %+v, want [other]", second.asked)
	}
}

func TestWantedCarriesAlbumAndRawArtist(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", artistRaw: "A, B", trackTitle: "song", album: strPtr("Record"), playedAt: 0},
	})
	source := &fakeLengths{name: "musicbrainz"}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{source}, nil, nil); err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	want := []matching.Wanted{
		{Artist: "A", Artists: []string{"A", "B"}, Title: "song", Album: strPtr("Record")},
	}
	if !reflect.DeepEqual(source.asked, want) {
		t.Fatalf("asked = %+v, want %+v", source.asked, want)
	}
}

func TestNoneIsRecordedAndNotAskedAgain(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{{artist: "A", trackTitle: "song", playedAt: 0}})
	source := &fakeLengths{name: "musicbrainz"}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{source}, nil, nil); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{source}, nil, nil); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(source.asked) != 1 {
		t.Fatalf("asked %d times, want 1", len(source.asked))
	}
	wantCache := map[trackKey]durationCacheEntry{
		{"A", "song"}: {length: nil, asked: []string{"musicbrainz"}},
	}
	if got := queryDurationCache(t, tx); !reflect.DeepEqual(got, wantCache) {
		t.Fatalf("cache = %+v, want %+v", got, wantCache)
	}
}

func TestUnavailableStopsOnlyThatSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "song", playedAt: 0},
		{artist: "B", trackTitle: "other", playedAt: 100},
	})
	broken := &fakeLengths{
		name: "musicbrainz",
		fail: map[trackKey]error{
			{"A", "song"}:  enrich.ErrLookupUnavailable,
			{"B", "other"}: enrich.ErrLookupUnavailable,
		},
	}
	fallback := &fakeLengths{
		name: "deezer",
		lengths: map[trackKey]*int{
			{"A", "song"}:  intPtr(200),
			{"B", "other"}: intPtr(210),
		},
	}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{broken, fallback}, nil, nil); err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if len(broken.asked) != 1 {
		t.Fatalf("broken asked %d times, want 1", len(broken.asked))
	}
	wantLengths := []listenLengthRow{
		{artist: "A", title: "song", length: intPtr(200)},
		{artist: "B", title: "other", length: intPtr(210)},
	}
	if got := queryListenLengths(t, tx); !reflect.DeepEqual(got, wantLengths) {
		t.Fatalf("lengths = %+v, want %+v", got, wantLengths)
	}
	for k, entry := range queryDurationCache(t, tx) {
		if slices.Contains(entry.asked, "musicbrainz") {
			t.Errorf("musicbrainz unexpectedly recorded in sources_asked for %+v", k)
		}
	}
}

func TestTransientErrorRecordsNothing(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "song", playedAt: 0},
		{artist: "B", trackTitle: "other", playedAt: 100},
	})
	flaky := &fakeLengths{
		name:    "musicbrainz",
		lengths: map[trackKey]*int{{"B", "other"}: intPtr(190)},
		fail:    map[trackKey]error{{"A", "song"}: connectErr("down")},
	}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{flaky}, nil, nil); err != nil {
		t.Fatalf("first run: %v", err)
	}
	wantCache := map[trackKey]durationCacheEntry{
		{"B", "other"}: {length: intPtr(190), asked: []string{"musicbrainz"}},
	}
	if got := queryDurationCache(t, tx); !reflect.DeepEqual(got, wantCache) {
		t.Fatalf("cache = %+v, want %+v", got, wantCache)
	}

	flaky.asked = nil
	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{flaky}, nil, nil); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(flaky.asked) != 1 || flaky.asked[0].Title != "song" {
		t.Fatalf("asked = %+v, want [song]", flaky.asked)
	}
}

func TestSourceThatKeepsTimingOutIsDroppedForTheRun(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	fail := make(map[trackKey]error)
	lengths := make(map[trackKey]*int)
	for i := range 6 {
		title := fmt.Sprintf("s%d", i)
		listens = append(listens, listenSeed{artist: "A", trackTitle: title, playedAt: int64(i)})
		fail[trackKey{"A", title}] = timeoutErr("slow")
		lengths[trackKey{"A", title}] = intPtr(200)
	}
	seedListens(t, tx, userID, listens)
	hung := &fakeLengths{name: "musicbrainz", fail: fail}
	fallback := &fakeLengths{name: "deezer", lengths: lengths}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{hung, fallback}, nil, nil); err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if len(hung.asked) != 3 {
		t.Fatalf("hung asked %d times, want 3", len(hung.asked))
	}
	if len(fallback.asked) != 6 {
		t.Fatalf("fallback asked %d times, want 6", len(fallback.asked))
	}
}

func TestOneFailureBetweenAnswersDoesNotDropTheSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	for i := range 6 {
		for n := range 6 - i {
			listens = append(listens, listenSeed{
				artist:     "A",
				trackTitle: fmt.Sprintf("s%d", i),
				playedAt:   int64(i*100 + n),
			})
		}
	}
	seedListens(t, tx, userID, listens)
	flaky := &fakeLengths{
		name: "musicbrainz",
		fail: map[trackKey]error{
			{"A", "s1"}: timeoutErr("slow"),
			{"A", "s3"}: timeoutErr("slow"),
			{"A", "s5"}: timeoutErr("slow"),
		},
	}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{flaky}, nil, nil); err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if len(flaky.asked) != 6 {
		t.Fatalf("flaky asked %d times, want 6", len(flaky.asked))
	}
}

func TestExistingUnknownRowIsEligibleForSourceNotYetAsked(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{{artist: "A", trackTitle: "song", playedAt: 0}})
	_, err := tx.Exec(context.Background(),
		`INSERT INTO track_durations (artist, track_title, duration_sec, sources_asked) VALUES ('A', 'song', NULL, ARRAY['deezer'])`,
	)
	if err != nil {
		t.Fatalf("insert track_durations: %v", err)
	}
	dz := &fakeLengths{name: "deezer", lengths: map[trackKey]*int{{"A", "song"}: intPtr(1)}}
	mb := &fakeLengths{name: "musicbrainz", lengths: map[trackKey]*int{{"A", "song"}: intPtr(230)}}

	if _, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{dz, mb}, nil, nil); err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if len(dz.asked) != 0 {
		t.Fatalf("deezer asked %+v, want empty", dz.asked)
	}
	wantCache := map[trackKey]durationCacheEntry{
		{"A", "song"}: {length: intPtr(230), asked: []string{"deezer", "musicbrainz"}},
	}
	if got := queryDurationCache(t, tx); !reflect.DeepEqual(got, wantCache) {
		t.Fatalf("cache = %+v, want %+v", got, wantCache)
	}
	wantLengths := []listenLengthRow{{artist: "A", title: "song", length: intPtr(230)}}
	if got := queryListenLengths(t, tx); !reflect.DeepEqual(got, wantLengths) {
		t.Fatalf("lengths = %+v, want %+v", got, wantLengths)
	}
}

func TestKnownLengthInCacheIsAppliedWithoutAsking(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{{artist: "A", trackTitle: "song", playedAt: 0}})
	_, err := tx.Exec(context.Background(),
		`INSERT INTO track_durations (artist, track_title, duration_sec) VALUES ('A', 'song', 240)`,
	)
	if err != nil {
		t.Fatalf("insert track_durations: %v", err)
	}
	source := &fakeLengths{name: "musicbrainz"}

	updated, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{source}, nil, nil)
	if err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if updated != 1 {
		t.Fatalf("updated = %d, want 1", updated)
	}
	if len(source.asked) != 0 {
		t.Fatalf("asked = %+v, want empty", source.asked)
	}
}

func TestBudgetLimitsItemsPerSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	for i := range 5 {
		listens = append(listens, listenSeed{artist: "A", trackTitle: fmt.Sprintf("s%d", i), playedAt: int64(i)})
	}
	seedListens(t, tx, userID, listens)
	capped := &fakeLengths{name: "musicbrainz"}
	free := &fakeLengths{name: "deezer"}

	_, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{capped, free}, map[string]int{"musicbrainz": 2}, nil)
	if err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if len(capped.asked) != 2 {
		t.Fatalf("capped asked %d, want 2", len(capped.asked))
	}
	if len(free.asked) != 5 {
		t.Fatalf("free asked %d, want 5", len(free.asked))
	}
}

func TestMostListenedTrackFirst(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "rare", playedAt: 0},
		{artist: "B", trackTitle: "hit", playedAt: 100},
		{artist: "B", trackTitle: "hit", playedAt: 200},
		{artist: "B", trackTitle: "hit", playedAt: 300},
	})
	source := &fakeLengths{name: "musicbrainz"}

	_, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{source}, map[string]int{"musicbrainz": 1}, nil)
	if err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if len(source.asked) != 1 || source.asked[0].Title != "hit" {
		t.Fatalf("asked = %+v, want [hit]", source.asked)
	}
}

func TestUserScopeLimitsSelectionAndUpdate(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	alice := addUser(t, tx, "alice")
	bob := addUser(t, tx, "bob")
	seedListens(t, tx, alice, []listenSeed{{artist: "A", trackTitle: "song", playedAt: 0}})
	seedListens(t, tx, bob, []listenSeed{{artist: "B", trackTitle: "other", playedAt: 0}})
	source := &fakeLengths{
		name: "musicbrainz",
		lengths: map[trackKey]*int{
			{"A", "song"}:  intPtr(200),
			{"B", "other"}: intPtr(210),
		},
	}

	updated, err := FillMissingDurations(context.Background(), tx, []enrich.LengthSource{source}, nil, &alice)
	if err != nil {
		t.Fatalf("FillMissingDurations: %v", err)
	}
	if updated != 1 {
		t.Fatalf("updated = %d, want 1", updated)
	}
	if len(source.asked) != 1 || source.asked[0].Title != "song" {
		t.Fatalf("asked = %+v, want [song]", source.asked)
	}
}
