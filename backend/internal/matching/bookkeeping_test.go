package matching

import (
	"slices"
	"testing"
)

func TestWasAsked(t *testing.T) {
	if WasAsked(nil, "musicbrainz") {
		t.Fatal("expected false for nil slice")
	}
	if WasAsked([]string{}, "musicbrainz") {
		t.Fatal("expected false for empty slice")
	}
	if WasAsked([]string{"deezer"}, "musicbrainz") {
		t.Fatal("expected false when source absent")
	}
	if !WasAsked([]string{"deezer", "musicbrainz"}, "musicbrainz") {
		t.Fatal("expected true when source present")
	}
}

func TestWithSource(t *testing.T) {
	got := WithSource(nil, "musicbrainz")
	if !slices.Equal(got, []string{"musicbrainz"}) {
		t.Fatalf("WithSource(nil) = %v, want [musicbrainz]", got)
	}

	orig := []string{"musicbrainz"}
	got = WithSource(orig, "deezer")
	if !slices.Equal(got, []string{"musicbrainz", "deezer"}) {
		t.Fatalf("WithSource append = %v, want [musicbrainz deezer]", got)
	}
	if !slices.Equal(orig, []string{"musicbrainz"}) {
		t.Fatalf("WithSource mutated input: %v", orig)
	}

	dup := WithSource(got, "musicbrainz")
	if !slices.Equal(dup, []string{"musicbrainz", "deezer"}) {
		t.Fatalf("WithSource duplicate = %v, want [musicbrainz deezer]", dup)
	}
	dup[0] = "changed"
	if got[0] != "musicbrainz" {
		t.Fatal("WithSource aliased input slice when source already present")
	}
}

func TestBookkeepingSQL(t *testing.T) {
	if got, want := WasAskedSQL("sources_asked", "$1"), "$1 = ANY(sources_asked)"; got != want {
		t.Fatalf("WasAskedSQL = %q, want %q", got, want)
	}
	want := "CASE WHEN $2 = ANY(sources_asked) THEN sources_asked ELSE array_append(sources_asked, $2) END"
	if got := WithSourceSQL("sources_asked", "$2"); got != want {
		t.Fatalf("WithSourceSQL = %q, want %q", got, want)
	}
}

func TestAlbumInfoZeroAndPopulated(t *testing.T) {
	var zero AlbumInfo
	if zero.ImageURL != nil || zero.MBID != nil || zero.TrackCount != nil {
		t.Fatalf("expected nil zero-value fields: %+v", zero)
	}
	info := AlbumInfo{
		ImageURL:   strPtr("https://example.com/cover.jpg"),
		MBID:       strPtr("mbid-1"),
		TrackCount: intPtr(12),
	}
	if *info.ImageURL != "https://example.com/cover.jpg" || *info.MBID != "mbid-1" || *info.TrackCount != 12 {
		t.Fatalf("unexpected AlbumInfo: %+v", info)
	}
}
