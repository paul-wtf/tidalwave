package stats

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func approx(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestOverlapSumsSmallerShareOfEveryArtist(t *testing.T) {
	you := map[string]int{"A": 6, "B": 3, "C": 1}
	partner := map[string]int{"A": 2, "B": 2, "D": 4}

	res := Compare(you, partner, 10)
	if res.Overlap == nil || !approx(*res.Overlap, 0.5) {
		t.Fatalf("Overlap = %v, want 0.5", res.Overlap)
	}
	if res.Listens != (CompareListens{You: 10, Partner: 8}) {
		t.Fatalf("Listens = %+v", res.Listens)
	}
	if res.SharedArtists != 2 {
		t.Fatalf("SharedArtists = %d, want 2", res.SharedArtists)
	}
}

func TestOverlapIsSymmetricAndOneForSameTaste(t *testing.T) {
	a := map[string]int{"A": 4, "B": 2}
	b := map[string]int{"A": 2, "B": 1, "C": 0}
	r := Compare(a, b, 10)
	if r.Overlap == nil || !approx(*r.Overlap, 1.0) {
		t.Fatalf("Overlap = %v, want 1.0", r.Overlap)
	}
	x := map[string]int{"A": 5, "B": 1}
	y := map[string]int{"B": 3, "C": 3}
	rxy := Compare(x, y, 10)
	ryx := Compare(y, x, 10)
	if rxy.Overlap == nil || ryx.Overlap == nil || !approx(*rxy.Overlap, *ryx.Overlap) {
		t.Fatalf("asymmetric overlap: %v vs %v", rxy.Overlap, ryx.Overlap)
	}
}

func TestNoCommonArtistIsZeroOverlap(t *testing.T) {
	r := Compare(map[string]int{"A": 3}, map[string]int{"B": 3}, 10)
	if r.Overlap == nil || *r.Overlap != 0 {
		t.Fatalf("Overlap = %v, want 0", r.Overlap)
	}
}

func TestOverlapUndefinedWhenOneSideEmpty(t *testing.T) {
	r := Compare(map[string]int{"A": 3}, map[string]int{}, 10)
	if r.Overlap != nil {
		t.Fatalf("Overlap = %v, want nil", *r.Overlap)
	}
	if len(r.Shared) != 0 || r.Shared == nil {
		t.Fatalf("Shared = %+v", r.Shared)
	}
	if !reflect.DeepEqual(r.OnlyYou, []OnlyArtist{{Artist: "A", Count: 3}}) {
		t.Fatalf("OnlyYou = %+v", r.OnlyYou)
	}
	if len(r.OnlyPartner) != 0 || r.OnlyPartner == nil {
		t.Fatalf("OnlyPartner = %+v", r.OnlyPartner)
	}
}

func TestSharedArtistsByCommonShare(t *testing.T) {
	you := map[string]int{"A": 6, "B": 3, "C": 1, "E": 10}
	partner := map[string]int{"A": 2, "B": 2, "D": 4, "E": 1}

	got := Compare(you, partner, 10).Shared
	want := []SharedArtist{
		{Artist: "A", You: 6, Partner: 2},
		{Artist: "B", You: 3, Partner: 2},
		{Artist: "E", You: 10, Partner: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Shared = %+v, want %+v", got, want)
	}
}

func TestOnlyListsMostPlayedFirst(t *testing.T) {
	you := map[string]int{"A": 1, "X": 2, "Y": 5, "Z": 2}
	partner := map[string]int{"A": 1, "P": 7}

	res := Compare(you, partner, 2)
	wantYou := []OnlyArtist{{Artist: "Y", Count: 5}, {Artist: "X", Count: 2}}
	wantPartner := []OnlyArtist{{Artist: "P", Count: 7}}
	if !reflect.DeepEqual(res.OnlyYou, wantYou) || !reflect.DeepEqual(res.OnlyPartner, wantPartner) {
		t.Fatalf("OnlyYou=%+v OnlyPartner=%+v", res.OnlyYou, res.OnlyPartner)
	}
}

func TestSpellingsOfOneArtistMatchAcrossPair(t *testing.T) {
	you := map[string]int{"The National": 4, "Beyonce": 1}
	partner := map[string]int{"National": 2, "Beyoncé": 3}

	res := Compare(you, partner, 10)
	if res.SharedArtists != 2 || res.Overlap == nil || !approx(*res.Overlap, 0.6) {
		t.Fatalf("res = %+v", res)
	}
	want := []SharedArtist{
		{Artist: "The National", You: 4, Partner: 2},
		{Artist: "Beyonce", You: 1, Partner: 3},
	}
	if !reflect.DeepEqual(res.Shared, want) || len(res.OnlyYou) != 0 || len(res.OnlyPartner) != 0 {
		t.Fatalf("res = %+v", res)
	}

	rev := Compare(partner, you, 10)
	if len(rev.Shared) != 2 || rev.Shared[0].Artist != "National" || rev.Shared[1].Artist != "Beyoncé" {
		t.Fatalf("rev.Shared = %+v", rev.Shared)
	}
}

func TestOnlyOneSideKeepsItsSpelling(t *testing.T) {
	res := Compare(map[string]int{"Sigur Ros": 2}, map[string]int{"Sigur Rós": 1, "The xx": 4}, 10)
	if !reflect.DeepEqual(res.Shared, []SharedArtist{{Artist: "Sigur Ros", You: 2, Partner: 1}}) ||
		!reflect.DeepEqual(res.OnlyPartner, []OnlyArtist{{Artist: "The xx", Count: 4}}) {
		t.Fatalf("res = %+v", res)
	}
}

func TestUnmergedSpellingsCountTogetherUnderMostPlayed(t *testing.T) {
	you := map[string]int{"The National": 3, "National": 1, "Muse": 2}
	partner := map[string]int{"the national": 2, "Muse": 2}

	res := Compare(you, partner, 10)
	if res.SharedArtists != 2 || res.Listens != (CompareListens{You: 6, Partner: 4}) ||
		res.Shared[0] != (SharedArtist{Artist: "The National", You: 4, Partner: 2}) || len(res.OnlyYou) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

func TestCompareCountsAndExtendedDB(t *testing.T) {
	tx := testdb.BeginTx(t, "stats_core")
	ctx := context.Background()
	aliceID := addUser(t, ctx, tx, "cmp_a")
	bobID := addUser(t, ctx, tx, "cmp_b")

	insertArtistTags(t, ctx, tx, "Daft Punk", []string{"electronic", "french house", "disco", "dance"})
	insertListens(t, ctx, tx, aliceID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "Aerodynamic", album: strPtr("Discovery"), playedAt: utc(2026, time.October, 1, 9, 0, 0)},
	})
	insertListens(t, ctx, tx, bobID, []listenSeed{
		{artist: "Daft Punk", trackTitle: "Aerodynamic (Remastered)", album: strPtr("Discovery (Deluxe)"), playedAt: utc(2026, time.October, 1, 21, 0, 0)},
	})

	aScope := utcScope(aliceID)
	bScope := utcScope(bobID)

	aArtists, err := ArtistCounts(ctx, tx, aScope)
	if err != nil {
		t.Fatalf("ArtistCounts alice: %v", err)
	}
	bArtists, err := ArtistCounts(ctx, tx, bScope)
	if err != nil {
		t.Fatalf("ArtistCounts bob: %v", err)
	}
	if aArtists["Daft Punk"] != 1 || bArtists["Daft Punk"] != 1 {
		t.Fatalf("artist counts: %v %v", aArtists, bArtists)
	}

	aTracks, err := TrackCounts(ctx, tx, aScope)
	if err != nil {
		t.Fatalf("TrackCounts alice: %v", err)
	}
	bTracks, err := TrackCounts(ctx, tx, bScope)
	if err != nil {
		t.Fatalf("TrackCounts bob: %v", err)
	}
	sharedTracks := CompareTracks(aTracks, bTracks, 10)
	wantTracks := []SharedTrack{{Track: "Aerodynamic", Artist: "Daft Punk", You: 1, Partner: 1}}
	if !reflect.DeepEqual(sharedTracks, wantTracks) {
		t.Fatalf("sharedTracks = %+v, want %+v", sharedTracks, wantTracks)
	}

	aAlbums, err := AlbumCounts(ctx, tx, aScope)
	if err != nil {
		t.Fatalf("AlbumCounts alice: %v", err)
	}
	bAlbums, err := AlbumCounts(ctx, tx, bScope)
	if err != nil {
		t.Fatalf("AlbumCounts bob: %v", err)
	}
	sharedAlbums := CompareAlbums(aAlbums, bAlbums, 10)
	wantAlbums := []SharedAlbum{{Album: "Discovery", Artist: "Daft Punk", You: 1, Partner: 1}}
	if !reflect.DeepEqual(sharedAlbums, wantAlbums) {
		t.Fatalf("sharedAlbums = %+v, want %+v", sharedAlbums, wantAlbums)
	}

	aGenres, err := GenreCounts(ctx, tx, aScope)
	if err != nil {
		t.Fatalf("GenreCounts alice: %v", err)
	}
	bGenres, err := GenreCounts(ctx, tx, bScope)
	if err != nil {
		t.Fatalf("GenreCounts bob: %v", err)
	}
	if _, hasFourth := aGenres["dance"]; hasFourth {
		t.Fatalf("expected only top %d tags, got %v", GenreTags, aGenres)
	}
	sharedGenres := CompareGenres(aGenres, bGenres, 10)
	wantGenres := []SharedGenre{
		{Genre: "disco", You: 1, Partner: 1},
		{Genre: "electronic", You: 1, Partner: 1},
		{Genre: "french house", You: 1, Partner: 1},
	}
	if !reflect.DeepEqual(sharedGenres, wantGenres) {
		t.Fatalf("sharedGenres = %+v, want %+v", sharedGenres, wantGenres)
	}
}
