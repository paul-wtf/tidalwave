package spellings

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

var t0 = time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)

type scrobble struct {
	artist     string
	trackTitle string
	album      *string
	playedAt   time.Time
}

func strPtr(s string) *string { return &s }

func makeScrobble(artist, track string, minutes int) scrobble {
	return scrobble{
		artist:     artist,
		trackTitle: track,
		album:      strPtr("Boxer"),
		playedAt:   t0.Add(time.Duration(minutes) * time.Minute),
	}
}

func addUser(t *testing.T, ctx context.Context, q db.Querier, username string) int {
	t.Helper()
	var id int
	if err := q.QueryRow(ctx, `INSERT INTO users (username) VALUES ($1) RETURNING id`, username).Scan(&id); err != nil {
		t.Fatalf("insert user %q: %v", username, err)
	}
	return id
}

func upsertListens(
	t *testing.T,
	ctx context.Context,
	q db.Querier,
	userID int,
	scrobbles []scrobble,
	aliases map[string]string,
	albumAliases map[ScopedKey]string,
	trackAliases map[ScopedKey]string,
) int {
	t.Helper()
	inserted := 0
	for _, s := range scrobbles {
		artist := s.artist
		if c, ok := aliases[artist]; ok {
			artist = c
		}
		var album *string
		if s.album != nil {
			a := *s.album
			if c, ok := albumAliases[ScopedKey{Artist: artist, Name: a}]; ok {
				a = c
			}
			album = &a
		}
		track := s.trackTitle
		if c, ok := trackAliases[ScopedKey{Artist: artist, Name: track}]; ok {
			track = c
		}
		tag, err := q.Exec(ctx, `
			INSERT INTO listens (user_id, track_title, track_title_raw, artist, artist_raw, album, album_raw, played_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT ON CONSTRAINT uq_listen_dedup DO NOTHING`,
			userID, track, s.trackTitle, artist, s.artist, album, s.album, s.playedAt,
		)
		if err != nil {
			t.Fatalf("insert listen: %v", err)
		}
		inserted += int(tag.RowsAffected())
	}
	return inserted
}

type artistPair struct {
	artist string
	raw    string
}

func getArtists(t *testing.T, ctx context.Context, q db.Querier, userID int) []artistPair {
	t.Helper()
	rows, err := q.Query(ctx,
		`SELECT artist, artist_raw FROM listens WHERE user_id = $1 ORDER BY played_at`,
		userID,
	)
	if err != nil {
		t.Fatalf("query artists: %v", err)
	}
	defer rows.Close()

	var res []artistPair
	for rows.Next() {
		var p artistPair
		if err := rows.Scan(&p.artist, &p.raw); err != nil {
			t.Fatalf("scan artist pair: %v", err)
		}
		res = append(res, p)
	}
	return res
}

func TestNewListenKeepsSpellingAsOriginal(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{makeScrobble("National", "Fake Empire", 0)}, nil, nil, nil)

	want := []artistPair{{"National", "National"}}
	if got := getArtists(t, ctx, tx, userID); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMergingRewritesArtistAndKeepsOriginal(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("The National", "Fake Empire", 0),
		makeScrobble("National", "Mistaken for Strangers", 5),
		makeScrobble("the national", "Apartment Story", 10),
	}, nil, nil, nil)

	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National", "the national"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	want := []artistPair{
		{"The National", "The National"},
		{"The National", "National"},
		{"The National", "the national"},
	}
	if got := getArtists(t, ctx, tx, userID); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMergesBelongToOneUser(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	alice := addUser(t, ctx, tx, "alice")
	bob := addUser(t, ctx, tx, "bob")

	upsertListens(t, ctx, tx, alice, []scrobble{makeScrobble("National", "Fake Empire", 0)}, nil, nil, nil)
	upsertListens(t, ctx, tx, bob, []scrobble{makeScrobble("National", "Fake Empire", 0)}, nil, nil, nil)

	if err := MergeSpellings(ctx, tx, alice, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	if got := getArtists(t, ctx, tx, alice); !reflect.DeepEqual(got, []artistPair{{"The National", "National"}}) {
		t.Fatalf("alice got %v", got)
	}
	if got := getArtists(t, ctx, tx, bob); !reflect.DeepEqual(got, []artistPair{{"National", "National"}}) {
		t.Fatalf("bob got %v", got)
	}
	bobAliases, err := AliasMap(ctx, tx, bob)
	if err != nil {
		t.Fatalf("AliasMap bob: %v", err)
	}
	if len(bobAliases) != 0 {
		t.Fatalf("bob aliases = %v, want empty", bobAliases)
	}
}

func TestNewListensInMergedSpellingArriveUnderCanonical(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	if err := MergeSpellings(ctx, tx, userID, "Sigur Rós", []string{"Sigur Ros"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}
	aliases, err := AliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("AliasMap: %v", err)
	}

	inserted := upsertListens(t, ctx, tx, userID, []scrobble{makeScrobble("Sigur Ros", "Hoppípolla", 0)}, aliases, nil, nil)
	if inserted != 1 {
		t.Fatalf("inserted = %d, want 1", inserted)
	}
	want := []artistPair{{"Sigur Rós", "Sigur Ros"}}
	if got := getArtists(t, ctx, tx, userID); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestListenSeenAgainAfterMergeIsNotStoredTwice(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	s := makeScrobble("National", "Fake Empire", 0)
	upsertListens(t, ctx, tx, userID, []scrobble{s}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}
	aliases, err := AliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("AliasMap: %v", err)
	}

	again := upsertListens(t, ctx, tx, userID, []scrobble{s}, aliases, nil, nil)
	if again != 0 {
		t.Fatalf("again = %d, want 0", again)
	}
}

func TestTwoSpellingsOfSameListenCanBothBeMerged(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("The National", "Fake Empire", 0),
		makeScrobble("National", "Fake Empire", 0),
	}, nil, nil, nil)

	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	if got := len(getArtists(t, ctx, tx, userID)); got != 2 {
		t.Fatalf("len = %d, want 2", got)
	}
}

func TestRemovingMergeRestoresOriginalSpelling(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("The National", "Fake Empire", 0),
		makeScrobble("National", "Mistaken for Strangers", 5),
		makeScrobble("the national", "Apartment Story", 10),
	}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National", "the national"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	removed, err := Unmerge(ctx, tx, userID, "The National", strPtr("National"))
	if err != nil {
		t.Fatalf("Unmerge: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}

	want := []artistPair{
		{"The National", "The National"},
		{"National", "National"},
		{"The National", "the national"},
	}
	if got := getArtists(t, ctx, tx, userID); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	aliases, err := AliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("AliasMap: %v", err)
	}
	if !reflect.DeepEqual(aliases, map[string]string{"the national": "The National"}) {
		t.Fatalf("aliases = %v", aliases)
	}
}

func TestRemovingWholeMergeRestoresEveryVariant(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("National", "Mistaken for Strangers", 5),
		makeScrobble("the national", "Apartment Story", 10),
	}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National", "the national"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	removed, err := Unmerge(ctx, tx, userID, "The National", nil)
	if err != nil {
		t.Fatalf("Unmerge: %v", err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2", removed)
	}

	want := []artistPair{
		{"National", "National"},
		{"the national", "the national"},
	}
	if got := getArtists(t, ctx, tx, userID); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	merges, err := ListMerges(ctx, tx, userID)
	if err != nil {
		t.Fatalf("ListMerges: %v", err)
	}
	if merges == nil || len(merges) != 0 {
		t.Fatalf("merges = %#v, want empty non-nil slice", merges)
	}
}

func TestMergingIntoVariantIsRefused(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}
	err := MergeSpellings(ctx, tx, userID, "National", []string{"NATIONAL"})
	var mergeErr *MergeError
	if !errors.As(err, &mergeErr) {
		t.Fatalf("err = %v, want *MergeError", err)
	}
}

func TestMergeNeedsVariantOtherThanCanonical(t *testing.T) {
	cases := []struct {
		name     string
		variants []string
	}{
		{"empty", []string{}},
		{"same_as_canonical", []string{"The National"}},
		{"whitespace_only", []string{"  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := testdb.BeginTx(t, "spellings")
			ctx := context.Background()
			userID := addUser(t, ctx, tx, "alice")

			err := MergeSpellings(ctx, tx, userID, "The National", tc.variants)
			var mergeErr *MergeError
			if !errors.As(err, &mergeErr) {
				t.Fatalf("variants=%v: err = %v, want *MergeError", tc.variants, err)
			}
		})
	}
}

func TestBlankCanonicalNameIsRefused(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	err := MergeSpellings(ctx, tx, userID, " ", []string{"National"})
	var mergeErr *MergeError
	if !errors.As(err, &mergeErr) {
		t.Fatalf("err = %v, want *MergeError", err)
	}
}

func TestMergingCanonicalNameMovesItsVariantsAlong(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("Natl", "Fake Empire", 0),
		makeScrobble("National", "Mistaken for Strangers", 5),
	}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "National", []string{"Natl"}); err != nil {
		t.Fatalf("MergeSpellings 1: %v", err)
	}
	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings 2: %v", err)
	}

	aliases, err := AliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("AliasMap: %v", err)
	}
	wantAliases := map[string]string{"Natl": "The National", "National": "The National"}
	if !reflect.DeepEqual(aliases, wantAliases) {
		t.Fatalf("aliases = %v, want %v", aliases, wantAliases)
	}
	for _, p := range getArtists(t, ctx, tx, userID) {
		if p.artist != "The National" {
			t.Fatalf("got artist %q, want The National", p.artist)
		}
	}
}

func TestVariantCanMoveToAnotherCanonicalName(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{makeScrobble("Kraftklub", "Songs für Liam", 0)}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "KRAFTKLUB", []string{"Kraftklub"}); err != nil {
		t.Fatalf("MergeSpellings 1: %v", err)
	}
	if err := MergeSpellings(ctx, tx, userID, "Kraft Klub", []string{"Kraftklub"}); err != nil {
		t.Fatalf("MergeSpellings 2: %v", err)
	}

	aliases, err := AliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("AliasMap: %v", err)
	}
	if !reflect.DeepEqual(aliases, map[string]string{"Kraftklub": "Kraft Klub"}) {
		t.Fatalf("aliases = %v", aliases)
	}
	if got := getArtists(t, ctx, tx, userID); !reflect.DeepEqual(got, []artistPair{{"Kraft Klub", "Kraftklub"}}) {
		t.Fatalf("artists = %v", got)
	}
}

func TestMergesAreListedWithListensOfEachSpelling(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("The National", "Fake Empire", 0),
		makeScrobble("National", "Mistaken for Strangers", 5),
		makeScrobble("National", "Apartment Story", 10),
		makeScrobble("the national", "Slow Show", 15),
	}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National", "the national"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	got, err := ListMerges(ctx, tx, userID)
	if err != nil {
		t.Fatalf("ListMerges: %v", err)
	}
	want := []Merge{
		{
			Canonical: "The National",
			Listens:   4,
			Variants: []ArtistCount{
				{Artist: "National", Listens: 2},
				{Artist: "the national", Listens: 1},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestMergingCarriesCoversTagsYearsAndDurationsOver(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{makeScrobble("National", "Fake Empire", 0)}, nil, nil, nil)

	if _, err := tx.Exec(ctx, `INSERT INTO album_art (artist, album, image_url) VALUES ($1, $2, $3)`, "National", "Boxer", "http://img/boxer.jpg"); err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO album_years (artist, album, year) VALUES ($1, $2, $3)`, "National", "Boxer", 2007); err != nil {
		t.Fatalf("insert album_years: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO artist_tags (artist, tags) VALUES ($1, $2)`, "National", []string{"indie rock", "indie"}); err != nil {
		t.Fatalf("insert artist_tags: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO track_durations (artist, track_title, duration_sec) VALUES ($1, $2, $3)`, "National", "Fake Empire", 205); err != nil {
		t.Fatalf("insert track_durations: %v", err)
	}

	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	var art string
	if err := tx.QueryRow(ctx, `SELECT image_url FROM album_art WHERE artist = $1`, "The National").Scan(&art); err != nil {
		t.Fatalf("select album_art: %v", err)
	}
	var year int
	if err := tx.QueryRow(ctx, `SELECT year FROM album_years WHERE artist = $1`, "The National").Scan(&year); err != nil {
		t.Fatalf("select album_years: %v", err)
	}
	var tags []string
	if err := tx.QueryRow(ctx, `SELECT tags FROM artist_tags WHERE artist = $1`, "The National").Scan(&tags); err != nil {
		t.Fatalf("select artist_tags: %v", err)
	}
	var duration int
	if err := tx.QueryRow(ctx, `SELECT duration_sec FROM track_durations WHERE artist = $1`, "The National").Scan(&duration); err != nil {
		t.Fatalf("select track_durations: %v", err)
	}

	if art != "http://img/boxer.jpg" || year != 2007 || !reflect.DeepEqual(tags, []string{"indie rock", "indie"}) || duration != 205 {
		t.Fatalf("got (%q, %d, %v, %d)", art, year, tags, duration)
	}
}

func TestKnownDataOfCanonicalNameIsNotOverwritten(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{makeScrobble("National", "Fake Empire", 0)}, nil, nil, nil)

	if _, err := tx.Exec(ctx, `INSERT INTO album_art (artist, album, image_url) VALUES ($1, $2, $3), ($4, $5, $6)`,
		"National", "Boxer", "http://img/other.jpg",
		"The National", "Boxer", "http://img/boxer.jpg",
	); err != nil {
		t.Fatalf("insert album_art: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO artist_tags (artist, tags) VALUES ($1, $2), ($3, $4)`,
		"National", []string{"rock"},
		"The National", []string{},
	); err != nil {
		t.Fatalf("insert artist_tags: %v", err)
	}

	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	var art string
	if err := tx.QueryRow(ctx, `SELECT image_url FROM album_art WHERE artist = $1`, "The National").Scan(&art); err != nil {
		t.Fatalf("select album_art: %v", err)
	}
	var tags []string
	if err := tx.QueryRow(ctx, `SELECT tags FROM artist_tags WHERE artist = $1`, "The National").Scan(&tags); err != nil {
		t.Fatalf("select artist_tags: %v", err)
	}
	if art != "http://img/boxer.jpg" {
		t.Fatalf("art = %q, want http://img/boxer.jpg", art)
	}
	if !reflect.DeepEqual(tags, []string{"rock"}) {
		t.Fatalf("tags = %v, want [rock]", tags)
	}
}

func TestSuggestionsGroupSpellingsByKeyWithListenCounts(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("The National", "Fake Empire", 0),
		makeScrobble("The National", "Slow Show", 1),
		makeScrobble("National", "Mistaken for Strangers", 2),
		makeScrobble("Sigur Ros", "Hoppípolla", 3),
		makeScrobble("Sigur Rós", "Glósóli", 4),
		makeScrobble("Sigur Rós", "Svefn-g-englar", 5),
		makeScrobble("Radiohead", "Reckoner", 6),
	}, nil, nil, nil)

	got, err := Suggestions(ctx, tx, userID, SuggestionLimit)
	if err != nil {
		t.Fatalf("Suggestions: %v", err)
	}
	want := []Suggestion{
		{
			Names: []ArtistCount{
				{Artist: "Sigur Rós", Listens: 2},
				{Artist: "Sigur Ros", Listens: 1},
			},
			Listens: 3,
		},
		{
			Names: []ArtistCount{
				{Artist: "The National", Listens: 2},
				{Artist: "National", Listens: 1},
			},
			Listens: 3,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestMergedSpellingsAreNoLongerSuggested(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	upsertListens(t, ctx, tx, userID, []scrobble{
		makeScrobble("The National", "Fake Empire", 0),
		makeScrobble("National", "Mistaken for Strangers", 2),
	}, nil, nil, nil)
	if err := MergeSpellings(ctx, tx, userID, "The National", []string{"National"}); err != nil {
		t.Fatalf("MergeSpellings: %v", err)
	}

	got, err := Suggestions(ctx, tx, userID, SuggestionLimit)
	if err != nil {
		t.Fatalf("Suggestions: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want empty non-nil slice", got)
	}
}

func TestSuggestionsOnlyLookAtUsersOwnListens(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	alice := addUser(t, ctx, tx, "alice")
	bob := addUser(t, ctx, tx, "bob")

	upsertListens(t, ctx, tx, alice, []scrobble{makeScrobble("The National", "Fake Empire", 0)}, nil, nil, nil)
	upsertListens(t, ctx, tx, bob, []scrobble{makeScrobble("National", "Fake Empire", 0)}, nil, nil, nil)

	got, err := Suggestions(ctx, tx, alice, SuggestionLimit)
	if err != nil {
		t.Fatalf("Suggestions: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want empty non-nil slice", got)
	}
}

func TestAlbumMergeSuggestionsMergeAndUnmerge(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "m1")

	upsertListens(t, ctx, tx, userID, []scrobble{
		{artist: "Daft Punk", trackTitle: "One More Time", album: strPtr("Discovery"), playedAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)},
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: strPtr("Discovery"), playedAt: time.Date(2026, 1, 1, 10, 5, 0, 0, time.UTC)},
		{artist: "Daft Punk", trackTitle: "Digital Love", album: strPtr("Discovery (Deluxe Edition)"), playedAt: time.Date(2026, 1, 1, 10, 10, 0, 0, time.UTC)},
	}, nil, nil, nil)

	sugg, err := AlbumSuggestions(ctx, tx, userID, SuggestionLimit)
	if err != nil {
		t.Fatalf("AlbumSuggestions: %v", err)
	}
	if len(sugg) != 1 || sugg[0].Artist != "Daft Punk" {
		t.Fatalf("sugg = %#v", sugg)
	}
	gotNames := []string{sugg[0].Names[0].Name, sugg[0].Names[1].Name}
	if !reflect.DeepEqual(gotNames, []string{"Discovery", "Discovery (Deluxe Edition)"}) {
		t.Fatalf("names = %v", gotNames)
	}

	if err := MergeAlbums(ctx, tx, userID, "Daft Punk", "Discovery", []string{"Discovery (Deluxe Edition)"}); err != nil {
		t.Fatalf("MergeAlbums: %v", err)
	}
	suggAfter, err := AlbumSuggestions(ctx, tx, userID, SuggestionLimit)
	if err != nil {
		t.Fatalf("AlbumSuggestions after: %v", err)
	}
	if suggAfter == nil || len(suggAfter) != 0 {
		t.Fatalf("suggAfter = %#v, want empty", suggAfter)
	}
	merges, err := ListAlbumMerges(ctx, tx, userID)
	if err != nil {
		t.Fatalf("ListAlbumMerges: %v", err)
	}
	if len(merges) != 1 || merges[0].Canonical != "Discovery" {
		t.Fatalf("merges = %#v", merges)
	}

	rows, err := tx.Query(ctx, `SELECT album, album_raw FROM listens WHERE user_id = $1`, userID)
	if err != nil {
		t.Fatalf("query albums: %v", err)
	}
	hasDeluxeRaw := false
	for rows.Next() {
		var a, raw string
		if err := rows.Scan(&a, &raw); err != nil {
			rows.Close()
			t.Fatalf("scan album: %v", err)
		}
		if a != "Discovery" {
			rows.Close()
			t.Fatalf("album = %q, want Discovery", a)
		}
		if raw == "Discovery (Deluxe Edition)" {
			hasDeluxeRaw = true
		}
	}
	rows.Close()
	if !hasDeluxeRaw {
		t.Fatal("expected album_raw = Discovery (Deluxe Edition)")
	}

	amap, err := AlbumAliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("AlbumAliasMap: %v", err)
	}
	upsertListens(t, ctx, tx, userID, []scrobble{
		{artist: "Daft Punk", trackTitle: "Harder Better", album: strPtr("Discovery (Deluxe Edition)"), playedAt: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)},
	}, nil, amap, nil)

	var latestAlbum, latestRaw string
	if err := tx.QueryRow(ctx,
		`SELECT album, album_raw FROM listens WHERE user_id = $1 AND track_title = $2`,
		userID, "Harder Better",
	).Scan(&latestAlbum, &latestRaw); err != nil {
		t.Fatalf("select latest listen: %v", err)
	}
	if latestAlbum != "Discovery" || latestRaw != "Discovery (Deluxe Edition)" {
		t.Fatalf("latest = (%q, %q)", latestAlbum, latestRaw)
	}

	removed, err := UnmergeAlbum(ctx, tx, userID, "Daft Punk", "Discovery", nil)
	if err != nil {
		t.Fatalf("UnmergeAlbum: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	mergesAfter, err := ListAlbumMerges(ctx, tx, userID)
	if err != nil {
		t.Fatalf("ListAlbumMerges after: %v", err)
	}
	if mergesAfter == nil || len(mergesAfter) != 0 {
		t.Fatalf("mergesAfter = %#v, want empty", mergesAfter)
	}
}

func TestTrackMergeSuggestionsMergeAndUnmerge(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "m2")

	upsertListens(t, ctx, tx, userID, []scrobble{
		{artist: "Queen", trackTitle: "Bohemian Rhapsody", album: strPtr("A Night at the Opera"), playedAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)},
		{artist: "Queen", trackTitle: "Bohemian Rhapsody - Remastered 2011", album: strPtr("A Night at the Opera"), playedAt: time.Date(2026, 1, 1, 10, 10, 0, 0, time.UTC)},
	}, nil, nil, nil)

	sugg, err := TrackSuggestions(ctx, tx, userID, SuggestionLimit)
	if err != nil {
		t.Fatalf("TrackSuggestions: %v", err)
	}
	if len(sugg) != 1 || sugg[0].Artist != "Queen" {
		t.Fatalf("sugg = %#v", sugg)
	}

	if err := MergeTracks(ctx, tx, userID, "Queen", "Bohemian Rhapsody", []string{"Bohemian Rhapsody - Remastered 2011"}); err != nil {
		t.Fatalf("MergeTracks: %v", err)
	}
	suggAfter, err := TrackSuggestions(ctx, tx, userID, SuggestionLimit)
	if err != nil {
		t.Fatalf("TrackSuggestions after: %v", err)
	}
	if suggAfter == nil || len(suggAfter) != 0 {
		t.Fatalf("suggAfter = %#v, want empty", suggAfter)
	}
	merges, err := ListTrackMerges(ctx, tx, userID)
	if err != nil {
		t.Fatalf("ListTrackMerges: %v", err)
	}
	if len(merges) != 1 || merges[0].Canonical != "Bohemian Rhapsody" {
		t.Fatalf("merges = %#v", merges)
	}

	tmap, err := TrackAliasMap(ctx, tx, userID)
	if err != nil {
		t.Fatalf("TrackAliasMap: %v", err)
	}
	upsertListens(t, ctx, tx, userID, []scrobble{
		{artist: "Queen", trackTitle: "Bohemian Rhapsody - Remastered 2011", album: strPtr("A Night at the Opera"), playedAt: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)},
	}, nil, nil, tmap)

	rows, err := tx.Query(ctx, `SELECT track_title, track_title_raw FROM listens WHERE user_id = $1`, userID)
	if err != nil {
		t.Fatalf("query titles: %v", err)
	}
	remasteredCount := 0
	for rows.Next() {
		var title, raw string
		if err := rows.Scan(&title, &raw); err != nil {
			rows.Close()
			t.Fatalf("scan title: %v", err)
		}
		if title != "Bohemian Rhapsody" {
			rows.Close()
			t.Fatalf("title = %q, want Bohemian Rhapsody", title)
		}
		if raw == "Bohemian Rhapsody - Remastered 2011" {
			remasteredCount++
		}
	}
	rows.Close()
	if remasteredCount != 2 {
		t.Fatalf("remasteredCount = %d, want 2", remasteredCount)
	}

	removed, err := UnmergeTrack(ctx, tx, userID, "Queen", "Bohemian Rhapsody", nil)
	if err != nil {
		t.Fatalf("UnmergeTrack: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	mergesAfter, err := ListTrackMerges(ctx, tx, userID)
	if err != nil {
		t.Fatalf("ListTrackMerges after: %v", err)
	}
	if mergesAfter == nil || len(mergesAfter) != 0 {
		t.Fatalf("mergesAfter = %#v, want empty", mergesAfter)
	}
}

func TestEmptyListsMarshalAsJSONArrays(t *testing.T) {
	tx := testdb.BeginTx(t, "spellings")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "empty")

	checks := []struct {
		name string
		fn   func() (any, error)
	}{
		{"ListMerges", func() (any, error) { return ListMerges(ctx, tx, userID) }},
		{"Suggestions", func() (any, error) { return Suggestions(ctx, tx, userID, 0) }},
		{"ListAlbumMerges", func() (any, error) { return ListAlbumMerges(ctx, tx, userID) }},
		{"AlbumSuggestions", func() (any, error) { return AlbumSuggestions(ctx, tx, userID, 0) }},
		{"ListTrackMerges", func() (any, error) { return ListTrackMerges(ctx, tx, userID) }},
		{"TrackSuggestions", func() (any, error) { return TrackSuggestions(ctx, tx, userID, 0) }},
	}

	for _, c := range checks {
		v, err := c.fn()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", c.name, err)
		}
		if string(b) != "[]" {
			t.Fatalf("%s JSON = %s, want []", c.name, string(b))
		}
	}
}
