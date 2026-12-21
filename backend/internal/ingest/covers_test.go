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

type albumKey struct {
	artist string
	album  string
}

type coverCall struct {
	artist    string
	artistRaw *string
	album     string
}

type fakeCovers struct {
	name   string
	covers map[albumKey]*matching.AlbumInfo
	fail   map[albumKey]error
	asked  []coverCall
}

func (f *fakeCovers) Name() string { return f.name }

func (f *fakeCovers) AlbumCover(_ context.Context, artist string, artistRaw *string, album string) (*matching.AlbumInfo, error) {
	f.asked = append(f.asked, coverCall{artist: artist, artistRaw: artistRaw, album: album})
	key := albumKey{artist: artist, album: album}
	if err, ok := f.fail[key]; ok {
		return nil, err
	}
	return f.covers[key], nil
}

type artEntry struct {
	imageURL   *string
	mbid       *string
	trackCount *int
	asked      []string
}

func queryAlbumArt(t *testing.T, q db.Querier) map[albumKey]artEntry {
	t.Helper()
	rows, err := q.Query(context.Background(),
		`SELECT artist, album, image_url, mbid, track_count, sources_asked FROM album_art`,
	)
	if err != nil {
		t.Fatalf("query album_art: %v", err)
	}
	defer rows.Close()
	out := make(map[albumKey]artEntry)
	for rows.Next() {
		var artist, album string
		var e artEntry
		if err := rows.Scan(&artist, &album, &e.imageURL, &e.mbid, &e.trackCount, &e.asked); err != nil {
			t.Fatalf("scan album_art: %v", err)
		}
		slices.Sort(e.asked)
		out[albumKey{artist: artist, album: album}] = e
	}
	return out
}

func TestCoverFromSecondSourceFillsMissingImage(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0},
		{artist: "B", trackTitle: "t", album: strPtr("Two"), playedAt: 10},
		{artist: "C", trackTitle: "t", album: nil, playedAt: 20},
	})
	mb := &fakeCovers{
		name: "musicbrainz",
		covers: map[albumKey]*matching.AlbumInfo{
			{"A", "One"}: {ImageURL: strPtr("https://caa/one.jpg")},
			{"B", "Two"}: {MBID: strPtr("rel-2"), TrackCount: intPtr(9)},
		},
	}
	dz := &fakeCovers{
		name: "deezer",
		covers: map[albumKey]*matching.AlbumInfo{
			{"B", "Two"}: {ImageURL: strPtr("https://dz/two.jpg")},
		},
	}

	written, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{mb, dz}, nil)
	if err != nil {
		t.Fatalf("FillMissingCovers: %v", err)
	}
	if written != 3 {
		t.Fatalf("written = %d, want 3", written)
	}
	wantArt := map[albumKey]artEntry{
		{"A", "One"}: {imageURL: strPtr("https://caa/one.jpg"), asked: []string{"musicbrainz"}},
		{"B", "Two"}: {imageURL: strPtr("https://dz/two.jpg"), mbid: strPtr("rel-2"), trackCount: intPtr(9), asked: []string{"deezer", "musicbrainz"}},
	}
	if got := queryAlbumArt(t, tx); !reflect.DeepEqual(got, wantArt) {
		t.Fatalf("art = %+v, want %+v", got, wantArt)
	}
	if len(dz.asked) != 1 || dz.asked[0].album != "Two" {
		t.Fatalf("deezer asked = %+v, want [Two]", dz.asked)
	}
}

func TestExistingMBIDIsKept(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0},
	})
	_, err := tx.Exec(context.Background(),
		`INSERT INTO album_art (artist, album, image_url, mbid, sources_asked) VALUES ('A', 'One', NULL, 'keep', ARRAY['deezer'])`,
	)
	if err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	mb := &fakeCovers{
		name: "musicbrainz",
		covers: map[albumKey]*matching.AlbumInfo{
			{"A", "One"}: {ImageURL: strPtr("https://caa/rg/front-250"), MBID: strPtr("other")},
		},
	}

	if _, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{mb}, nil); err != nil {
		t.Fatalf("FillMissingCovers: %v", err)
	}
	wantArt := map[albumKey]artEntry{
		{"A", "One"}: {imageURL: strPtr("https://caa/rg/front-250"), mbid: strPtr("keep"), asked: []string{"deezer", "musicbrainz"}},
	}
	if got := queryAlbumArt(t, tx); !reflect.DeepEqual(got, wantArt) {
		t.Fatalf("art = %+v, want %+v", got, wantArt)
	}
}

func TestAlbumsWithCoverAreNotAsked(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0},
	})
	_, err := tx.Exec(context.Background(),
		`INSERT INTO album_art (artist, album, image_url) VALUES ('A', 'One', 'https://have.jpg')`,
	)
	if err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	source := &fakeCovers{name: "deezer"}

	written, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{source}, nil)
	if err != nil {
		t.Fatalf("FillMissingCovers: %v", err)
	}
	if written != 0 {
		t.Fatalf("written = %d, want 0", written)
	}
	if len(source.asked) != 0 {
		t.Fatalf("asked = %+v, want empty", source.asked)
	}
}

func TestUnknownAlbumIsRecordedAndNotAskedAgain(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0},
	})
	source := &fakeCovers{name: "deezer"}

	if _, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{source}, nil); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if _, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{source}, nil); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(source.asked) != 1 {
		t.Fatalf("asked %d times, want 1", len(source.asked))
	}
	wantArt := map[albumKey]artEntry{
		{"A", "One"}: {asked: []string{"deezer"}},
	}
	if got := queryAlbumArt(t, tx); !reflect.DeepEqual(got, wantArt) {
		t.Fatalf("art = %+v, want %+v", got, wantArt)
	}
}

func TestCoversUnavailableStopsOnlyThatSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", trackTitle: "t", album: strPtr("One"), playedAt: 0},
		{artist: "B", trackTitle: "t", album: strPtr("Two"), playedAt: 10},
	})
	broken := &fakeCovers{
		name: "musicbrainz",
		fail: map[albumKey]error{
			{"A", "One"}: enrich.ErrLookupUnavailable,
			{"B", "Two"}: enrich.ErrLookupUnavailable,
		},
	}
	fallback := &fakeCovers{name: "deezer"}

	if _, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{broken, fallback}, nil); err != nil {
		t.Fatalf("FillMissingCovers: %v", err)
	}
	if len(broken.asked) != 1 {
		t.Fatalf("broken asked %d, want 1", len(broken.asked))
	}
	if len(fallback.asked) != 2 {
		t.Fatalf("fallback asked %d, want 2", len(fallback.asked))
	}
}

func TestCoversBudgetLimitsItemsPerSource(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "alice")
	var listens []listenSeed
	for i := range 4 {
		listens = append(listens, listenSeed{
			artist:     "A",
			trackTitle: "t",
			album:      strPtr(fmt.Sprintf("Album %d", i)),
			playedAt:   int64(i),
		})
	}
	seedListens(t, tx, userID, listens)
	capped := &fakeCovers{name: "musicbrainz"}

	if _, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{capped}, map[string]int{"musicbrainz": 3}); err != nil {
		t.Fatalf("FillMissingCovers: %v", err)
	}
	if len(capped.asked) != 3 {
		t.Fatalf("capped asked %d, want 3", len(capped.asked))
	}
}

func TestRawArtistIsPassedAlong(t *testing.T) {
	tx := testdb.BeginTx(t, "ingest")
	userID := addUser(t, tx, "bob")
	seedListens(t, tx, userID, []listenSeed{
		{artist: "A", artistRaw: "A, B", trackTitle: "t", album: strPtr("One"), playedAt: 0},
	})
	source := &fakeCovers{name: "deezer"}

	if _, err := FillMissingCovers(context.Background(), tx, []enrich.CoverSource{source}, nil); err != nil {
		t.Fatalf("FillMissingCovers: %v", err)
	}
	want := []coverCall{{artist: "A", artistRaw: strPtr("A, B"), album: "One"}}
	if !reflect.DeepEqual(source.asked, want) {
		t.Fatalf("asked = %+v, want %+v", source.asked, want)
	}
}
