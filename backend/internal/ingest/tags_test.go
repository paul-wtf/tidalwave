package ingest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/enrich"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

type fakeGenres struct {
	name   string
	genres map[string][]string
	errs   map[string]error
	calls  []string
}

func (f *fakeGenres) Name() string { return f.name }

func (f *fakeGenres) ArtistGenres(_ context.Context, artist string) ([]string, error) {
	f.calls = append(f.calls, artist)
	if err, ok := f.errs[artist]; ok {
		return nil, err
	}
	return f.genres[artist], nil
}

func seedArtists(t *testing.T, q db.Querier, artists []string) int {
	t.Helper()
	userID := addUser(t, q, "alice")
	listens := make([]listenSeed, len(artists))
	for i, a := range artists {
		listens[i] = listenSeed{artist: a, trackTitle: "t", playedAt: int64(i * 10)}
	}
	seedListens(t, q, userID, listens)
	return userID
}

type tagsEntry struct {
	tags  []string
	asked []string
}

func queryArtistTags(t *testing.T, q db.Querier) map[string]tagsEntry {
	t.Helper()
	rows, err := q.Query(context.Background(), `SELECT artist, tags, sources_asked FROM artist_tags`)
	if err != nil {
		t.Fatalf("query artist_tags: %v", err)
	}
	defer rows.Close()
	out := make(map[string]tagsEntry)
	for rows.Next() {
		var artist string
		var e tagsEntry
		if err := rows.Scan(&artist, &e.tags, &e.asked); err != nil {
			t.Fatalf("scan artist_tags: %v", err)
		}
		if e.tags == nil {
			e.tags = []string{}
		}
		slices.Sort(e.asked)
		out[artist] = e
	}
	return out
}

func TestArtistsWithoutTagsAreRememberedPerSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"Daft Punk", "Daft Punk", "Nobody"})
	mb := &fakeGenres{
		name:   "musicbrainz",
		genres: map[string][]string{"Daft Punk": {"electronic", "house"}},
	}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{mb}, nil)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	want := map[string]tagsEntry{
		"Daft Punk": {tags: []string{"electronic", "house"}, asked: []string{"musicbrainz"}},
		"Nobody":    {tags: []string{}, asked: []string{"musicbrainz"}},
	}
	if got := queryArtistTags(t, tx); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}

	written, err = FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{mb}, nil)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if written != 0 {
		t.Fatalf("second written = %d, want 0", written)
	}
	slices.Sort(mb.calls)
	if !reflect.DeepEqual(mb.calls, []string{"Daft Punk", "Nobody"}) {
		t.Fatalf("calls = %v, want [Daft Punk Nobody]", mb.calls)
	}
}

func TestEmptyTagsFromAnotherSourceGetSecondChanceOnMusicBrainz(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"Nobody"})
	_, err := tx.Exec(context.Background(),
		`INSERT INTO artist_tags (artist, tags, sources_asked) VALUES ('Nobody', '{}', ARRAY['lastfm'])`,
	)
	if err != nil {
		t.Fatalf("insert artist_tags: %v", err)
	}
	mb := &fakeGenres{name: "musicbrainz", genres: map[string][]string{"Nobody": {"hardstyle"}}}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{mb}, nil)
	if err != nil {
		t.Fatalf("FillMissingArtistTags: %v", err)
	}
	if written != 1 {
		t.Fatalf("written = %d, want 1", written)
	}
	want := map[string]tagsEntry{
		"Nobody": {tags: []string{"hardstyle"}, asked: []string{"lastfm", "musicbrainz"}},
	}
	if got := queryArtistTags(t, tx); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
}

func TestKnownTagsAreNotOverwrittenOrAsked(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"Daft Punk"})
	_, err := tx.Exec(context.Background(),
		`INSERT INTO artist_tags (artist, tags, sources_asked) VALUES ('Daft Punk', ARRAY['house'], ARRAY['lastfm'])`,
	)
	if err != nil {
		t.Fatalf("insert artist_tags: %v", err)
	}
	mb := &fakeGenres{name: "musicbrainz", genres: map[string][]string{"Daft Punk": {"french house"}}}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{mb}, nil)
	if err != nil {
		t.Fatalf("FillMissingArtistTags: %v", err)
	}
	if written != 0 {
		t.Fatalf("written = %d, want 0", written)
	}
	if len(mb.calls) != 0 {
		t.Fatalf("calls = %v, want empty", mb.calls)
	}
}

func TestTagsFailedLookupWritesNoRowAndIsRetried(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"A", "B"})
	source := &fakeGenres{
		name:   "musicbrainz",
		genres: map[string][]string{"A": {"rock"}},
		errs:   map[string]error{"A": connectErr("down")},
	}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{source}, nil)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if written != 1 {
		t.Fatalf("written = %d, want 1", written)
	}
	want := map[string]tagsEntry{
		"B": {tags: []string{}, asked: []string{"musicbrainz"}},
	}
	if got := queryArtistTags(t, tx); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}

	source.errs = nil
	source.calls = nil
	written, err = FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{source}, nil)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if written != 1 {
		t.Fatalf("second written = %d, want 1", written)
	}
	if !reflect.DeepEqual(source.calls, []string{"A"}) {
		t.Fatalf("calls = %v, want [A]", source.calls)
	}
}

func TestTagsUnavailableStopsOnlyThatSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"A", "B"})
	broken := &fakeGenres{
		name: "deezer",
		errs: map[string]error{
			"A": enrich.ErrLookupUnavailable,
			"B": enrich.ErrLookupUnavailable,
		},
	}
	fallback := &fakeGenres{
		name:   "musicbrainz",
		genres: map[string][]string{"A": {"rock"}, "B": {"pop"}},
	}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{broken, fallback}, nil)
	if err != nil {
		t.Fatalf("FillMissingArtistTags: %v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	if len(broken.calls) != 1 {
		t.Fatalf("broken calls = %d, want 1", len(broken.calls))
	}
}

func TestTagsBudgetLimitsArtistsPerSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"A", "B", "C"})
	capped := &fakeGenres{name: "musicbrainz"}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{capped}, map[string]int{"musicbrainz": 2})
	if err != nil {
		t.Fatalf("FillMissingArtistTags: %v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	if len(capped.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(capped.calls))
	}
}

func TestTagsBudgetedPickRotatesPastArtistsThatKeepFailing(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	artists := make([]string, 0, 31)
	errs := make(map[string]error, 30)
	for i := range 30 {
		name := fmt.Sprintf("Bad %d", i)
		artists = append(artists, name)
		errs[name] = connectErr("down")
	}
	artists = append(artists, "Good")
	seedArtists(t, tx, artists)

	source := &fakeGenres{
		name:   "musicbrainz",
		genres: map[string][]string{"Good": {"rock"}},
		errs:   errs,
	}

	if _, err := tx.Exec(context.Background(), `SELECT setseed(0.42)`); err != nil {
		t.Fatalf("setseed: %v", err)
	}
	found := false
	for range 300 {
		written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{source}, map[string]int{"musicbrainz": 3})
		if err != nil {
			t.Fatalf("FillMissingArtistTags: %v", err)
		}
		if written > 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("the good artist was never picked")
	}
}

func TestMostListenedArtistFirst(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	seedArtists(t, tx, []string{"Top", "Top", "Top", "Top", "Rare"})
	source := &fakeGenres{
		name:   "musicbrainz",
		genres: map[string][]string{"Top": {"rock"}, "Rare": {"pop"}},
	}

	written, err := FillMissingArtistTags(context.Background(), tx, []enrich.GenreSource{source}, map[string]int{"musicbrainz": 1})
	if err != nil {
		t.Fatalf("FillMissingArtistTags: %v", err)
	}
	if written != 1 {
		t.Fatalf("written = %d, want 1", written)
	}
	if !reflect.DeepEqual(source.calls, []string{"Top"}) {
		t.Fatalf("calls = %v, want [Top]", source.calls)
	}
}
