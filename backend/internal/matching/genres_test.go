package matching

import (
	"slices"
	"testing"
)

func TestPickGenresKeepsWeightyTagsLowerCasedInOrder(t *testing.T) {
	raw := []WeightedTag{
		{"Industrial Metal", 100},
		{"metal", 71},
		{"industrial", 66},
		{"rock", 37},
		{"hard rock", 12},
		{"heavy metal", 10},
	}
	got := PickGenres("Rammstein", raw)
	want := []string{"industrial metal", "metal", "industrial", "rock"}
	if !slices.Equal(got, want) {
		t.Fatalf("PickGenres = %v, want %v", got, want)
	}
}

func TestPickGenresDropsNonGenreTags(t *testing.T) {
	raw := []WeightedTag{
		{"pop", 100},
		{"female vocalists", 71},
		{"80s", 52},
		{"seen live", 50},
		{"Cher", 45},
		{"favorites", 44},
		{"1998", 43},
		{"2010s", 42},
		{"american", 41},
		{"dance", 40},
	}
	got := PickGenres("Cher", raw)
	want := []string{"pop", "dance"}
	if !slices.Equal(got, want) {
		t.Fatalf("PickGenres = %v, want %v", got, want)
	}
}

func TestPickGenresMatchesTheArtistNameLoosely(t *testing.T) {
	raw := []WeightedTag{
		{"daftpunk", 100},
		{"DAFT PUNK", 90},
		{"house", 80},
	}
	got := PickGenres("Daft Punk", raw)
	want := []string{"house"}
	if !slices.Equal(got, want) {
		t.Fatalf("PickGenres = %v, want %v", got, want)
	}
}

func TestPickGenresCapsTheListAndSkipsDuplicates(t *testing.T) {
	raw := []WeightedTag{
		{"a", 100},
		{"A", 99},
		{"b", 98},
		{"c", 97},
		{"d", 96},
		{"e", 95},
		{"f", 94},
	}
	got := PickGenres("X", raw)
	want := []string{"a", "b", "c", "d", "e"}
	if !slices.Equal(got, want) {
		t.Fatalf("PickGenres = %v, want %v", got, want)
	}
}

func TestPickGenresEdgeCases(t *testing.T) {
	raw := []WeightedTag{
		{"  ", 100},
		{"ambient", 19},
		{"synthpop", 20},
		{"00s", 80},
		{"90s", 80},
		{"2020", 80},
		{"1990s", 80},
		{"80s pop", 80},
		{"19900", 80},
		{"strasse", 90},
		{"str_aße!", 90},
		{"electronic", 50},
	}
	got := PickGenres("Straße", raw)
	want := []string{"synthpop", "80s pop", "19900", "electronic"}
	if !slices.Equal(got, want) {
		t.Fatalf("PickGenres = %v, want %v", got, want)
	}
}

func TestPickGenresPreservesNonASCIIWordsInSquash(t *testing.T) {
	raw := []WeightedTag{
		{"Röyksopp", 100},
		{"röyksopp!", 90},
		{"royksopp", 80},
		{"downtempo", 70},
	}
	got := PickGenres("Röyksopp", raw)
	want := []string{"royksopp", "downtempo"}
	if !slices.Equal(got, want) {
		t.Fatalf("PickGenres = %v, want %v", got, want)
	}
}

func TestPickGenresEmptyReturnsEmptySlice(t *testing.T) {
	got := PickGenres("Artist", nil)
	if got == nil || len(got) != 0 {
		t.Fatalf("PickGenres(nil) = %#v, want empty non-nil slice", got)
	}
}
