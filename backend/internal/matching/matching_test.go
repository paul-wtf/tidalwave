package matching

import (
	"slices"
	"testing"
)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

var testWanted = WantedFor(
	"Nova Rail, Kite Sun",
	strPtr("Nova Rail, Kite Sun"),
	"Glass Hour (feat. Kite Sun)",
	strPtr("Glass Hour"),
)

func makeCandidate(opts ...func(*TrackCandidate)) TrackCandidate {
	c := TrackCandidate{
		Title:       "Glass Hour",
		Artists:     []string{"Nova Rail"},
		Albums:      []string{"Glass Hour"},
		LengthSec:   intPtr(201),
		Score:       100,
		FullCredits: false,
	}
	for _, opt := range opts {
		opt(&c)
	}
	return c
}

func TestWantedSplitsAndDeduplicatesArtists(t *testing.T) {
	w := WantedFor("Nova Rail", strPtr("Nova Rail, Kite Sun"), "Glass Hour", nil)
	if w.Artist != "Nova Rail" {
		t.Fatalf("Artist = %q, want %q", w.Artist, "Nova Rail")
	}
	want := []string{"Nova Rail", "Kite Sun"}
	if !slices.Equal(w.Artists, want) {
		t.Fatalf("Artists = %v, want %v", w.Artists, want)
	}
}

func TestWantedForNilAndEmptyArtistRaw(t *testing.T) {
	for _, raw := range []*string{nil, strPtr("")} {
		w := WantedFor("Nova Rail, Kite Sun", raw, "Glass Hour", nil)
		want := []string{"Nova Rail", "Kite Sun"}
		if !slices.Equal(w.Artists, want) {
			t.Fatalf("raw=%v: Artists = %v, want %v", raw, w.Artists, want)
		}
	}
}

func TestFeatPartAndPunctuationAreIgnored(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) { c.Title = "Glass Hour!" })
	if !Accepts(testWanted, c) {
		t.Fatal("expected candidate to be accepted")
	}
}

func TestWithAndFromPartsAreIgnored(t *testing.T) {
	if TitleKey(`Glass Hour (from the Series "Night Shift")`) != TitleKey("Glass Hour") {
		t.Fatal("from part was not ignored")
	}
	if TitleKey("Glass Hour [with Kite Sun]") != TitleKey("Glass Hour") {
		t.Fatal("with part was not ignored")
	}
}

func TestExtendedMixIsADifferentTitle(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) { c.Title = "Glass Hour (Extended Mix)" })
	if Accepts(testWanted, c) {
		t.Fatal("expected extended mix to be rejected")
	}
}

func TestUnrelatedTopHitIsRejected(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) {
		c.Title = "Paper Crown"
		c.Artists = []string{"Big Star Name"}
	})
	if Accepts(testWanted, c) {
		t.Fatal("expected unrelated top hit to be rejected")
	}
}

func TestOtherArtistWithSameTitleIsRejected(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) { c.Artists = []string{"Somebody Else"} })
	if Accepts(testWanted, c) {
		t.Fatal("expected other artist to be rejected")
	}
}

func TestSameNamedArtistOnOtherAlbumIsRejected(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) { c.Albums = []string{"Club Night Mix 2011"} })
	if Accepts(testWanted, c) {
		t.Fatal("expected other album to be rejected")
	}
}

func TestDeluxeEditionCountsAsSameAlbum(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) {
		c.Albums = []string{"Other Record", "Glass Hour (Deluxe Edition)"}
	})
	if !Accepts(testWanted, c) {
		t.Fatal("expected deluxe edition to be accepted")
	}
	if AlbumKey("Glass Hour [Remastered 2020]") != AlbumKey("Glass Hour") {
		t.Fatal("expected remastered edition to match base album key")
	}
}

func TestLengthOutsideBoundsIsRejected(t *testing.T) {
	cases := []struct {
		name string
		len  *int
		want bool
	}{
		{"too short", intPtr(12), false},
		{"nil", nil, false},
		{"too long", intPtr(10801), false},
		{"min bound", intPtr(30), true},
		{"max bound", intPtr(10800), true},
	}
	for _, tc := range cases {
		c := makeCandidate(func(c *TrackCandidate) { c.LengthSec = tc.len })
		if got := Accepts(testWanted, c); got != tc.want {
			t.Errorf("%s: Accepts = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNoAlbumMultiArtistNeedsFullCredits(t *testing.T) {
	w := WantedFor("Nova Rail, Kite Sun", strPtr("Nova Rail, Kite Sun"), "Glass Hour", nil)

	c1 := makeCandidate(func(c *TrackCandidate) {
		c.Albums = nil
		c.FullCredits = false
	})
	if Accepts(w, c1) {
		t.Fatal("expected rejection without full credits")
	}

	c2 := makeCandidate(func(c *TrackCandidate) {
		c.Albums = nil
		c.FullCredits = true
	})
	if Accepts(w, c2) {
		t.Fatal("expected rejection when only one artist credited")
	}

	c3 := makeCandidate(func(c *TrackCandidate) {
		c.Albums = nil
		c.Artists = []string{"Nova Rail", "Kite Sun"}
		c.FullCredits = true
	})
	if !Accepts(w, c3) {
		t.Fatal("expected acceptance with full credits matching all artists")
	}
}

func TestNoAlbumSingleArtistNeedsNoAlbumMatch(t *testing.T) {
	w := WantedFor("Nova Rail", strPtr("Nova Rail"), "Glass Hour", nil)
	c := makeCandidate(func(c *TrackCandidate) { c.Albums = []string{"Anything"} })
	if !Accepts(w, c) {
		t.Fatal("expected acceptance for single artist without album")
	}
}

func TestAccentsAndScandinavianLettersFold(t *testing.T) {
	w := WantedFor("Øland", strPtr("Øland"), "Café", nil)
	c := makeCandidate(func(c *TrackCandidate) {
		c.Title = "Cafe"
		c.Artists = []string{"Oland"}
		c.Albums = nil
	})
	if !Accepts(w, c) {
		t.Fatal("expected accents and Scandinavian letters to fold")
	}
}

func TestPickLengthTakesMostCommonAmongAccepted(t *testing.T) {
	got, ok := PickLength(testWanted, []TrackCandidate{
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(201); c.Score = 90 }),
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(200); c.Score = 99 }),
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(201); c.Score = 80 }),
	})
	if !ok || got != 201 {
		t.Fatalf("PickLength = (%d, %v), want (201, true)", got, ok)
	}
}

func TestPickLengthTieGoesToBestScore(t *testing.T) {
	got, ok := PickLength(testWanted, []TrackCandidate{
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(199); c.Score = 50 }),
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(205); c.Score = 99 }),
	})
	if !ok || got != 205 {
		t.Fatalf("PickLength = (%d, %v), want (205, true)", got, ok)
	}
}

func TestPickLengthOnlyLooksAtFiveBest(t *testing.T) {
	candidates := make([]TrackCandidate, 0, 6)
	for i := range 5 {
		candidates = append(candidates, makeCandidate(func(c *TrackCandidate) {
			c.Title = "Other " + string(rune('0'+i))
			c.Score = 100 - i
		}))
	}
	candidates = append(candidates, makeCandidate(func(c *TrackCandidate) { c.Score = 1 }))

	if got, ok := PickLength(testWanted, candidates); ok {
		t.Fatalf("PickLength = (%d, true), want (0, false)", got)
	}
}

func TestPickLengthNoneWithoutAcceptedCandidate(t *testing.T) {
	c := makeCandidate(func(c *TrackCandidate) { c.Artists = []string{"Somebody Else"} })
	if got, ok := PickLength(testWanted, []TrackCandidate{c}); ok {
		t.Fatalf("PickLength = (%d, true), want (0, false)", got)
	}
}

func TestPickLengthDoesNotMutateInput(t *testing.T) {
	in := []TrackCandidate{
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(199); c.Score = 50 }),
		makeCandidate(func(c *TrackCandidate) { c.LengthSec = intPtr(205); c.Score = 99 }),
	}
	_, _ = PickLength(testWanted, in)
	if in[0].Score != 50 || in[1].Score != 99 {
		t.Fatalf("PickLength mutated input slice order: %v", in)
	}
}

func TestAcceptsAlbumNeedsTitleAndArtist(t *testing.T) {
	artists := testWanted.Artists
	if !AcceptsAlbum(artists, "Glass Hour", "Glass Hour (Deluxe)", []string{"Kite Sun"}) {
		t.Fatal("expected album match with deluxe suffix and shared artist")
	}
	if AcceptsAlbum(artists, "Glass Hour", "Glass Hour", []string{"Somebody Else"}) {
		t.Fatal("expected rejection for other artist")
	}
	if AcceptsAlbum(artists, "Glass Hour", "Paper Crown", []string{"Nova Rail"}) {
		t.Fatal("expected rejection for different album title")
	}
}

func TestBareTitle(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Glass Hour (feat. Kite Sun)", "Glass Hour"},
		{"Glass Hour [FEAT. Kite Sun]", "Glass Hour"},
		{"Glass Hour (With Kite Sun)", "Glass Hour"},
		{"Glass Hour (from the Film)", "Glass Hour"},
		{"Glass Hour (Extended Mix)", "Glass Hour (Extended Mix)"},
		{"(feat. Kite Sun)", "(feat. Kite Sun)"},
		{"  Glass   Hour (ft. A)  ", "Glass Hour"},
	}
	for _, tc := range cases {
		if got := BareTitle(tc.in); got != tc.want {
			t.Errorf("BareTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestUndecomposedAndUnicodeFolding(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Øland Æon Œuvre Łódź Đorđe Ðurđa", "oland aeon oeuvre lodz dorde durda"},
		{"Straße", "strasse"},
		{"Café Naïve Ångström", "cafe naive angstrom"},
		{"foo_bar--baz!", "foo bar baz"},
		{"ﬁancé", "fiance"},
	}
	for _, tc := range cases {
		if got := NameKey(tc.in); got != tc.want {
			t.Errorf("NameKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestUnicodeWordBoundariesInCreditAndEditionParts(t *testing.T) {
	if TitleKey("Song (featö)") != "song feato" {
		t.Fatalf("TitleKey(%q) = %q, want %q", "Song (featö)", TitleKey("Song (featö)"), "song feato")
	}
	if AlbumKey("Album (ödeluxe)") != "album odeluxe" {
		t.Fatalf("AlbumKey(%q) = %q, want %q", "Album (ödeluxe)", AlbumKey("Album (ödeluxe)"), "album odeluxe")
	}
	if AlbumKey("Album (deluxe_edition)") != "album deluxe edition" {
		t.Fatalf("AlbumKey(%q) = %q, want %q", "Album (deluxe_edition)", AlbumKey("Album (deluxe_edition)"), "album deluxe edition")
	}
}

func TestSplitArtists(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"Nova Rail, Kite Sun", []string{"Nova Rail", "Kite Sun"}},
		{"Earth, Wind & Fire", []string{"Earth", "Wind & Fire"}},
		{"A,B", []string{"A,B"}},
		{"  A ,  , B ", []string{"A", "B"}},
		{"", nil},
	}
	for _, tc := range cases {
		if got := SplitArtists(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("SplitArtists(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
