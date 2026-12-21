package spellings

import "testing"

func TestNormalizeVectors(t *testing.T) {
	cases := []struct {
		input    string
		spelling string
		track    string
	}{
		{"The National", "national", "thenational"},
		{"National", "national", "national"},
		{"the national", "national", "thenational"},
		{"Sigur Ros", "sigurros", "sigurros"},
		{"Sigur Rós", "sigurros", "sigurros"},
		{"Kraftklub", "kraftklub", "kraftklub"},
		{"KRAFTKLUB", "kraftklub", "kraftklub"},
		{"A & B", "aandb", "ab"},
		{"A and B", "aandb", "aandb"},
		{"Simon & Garfunkel", "simonandgarfunkel", "simongarfunkel"},
		{"X feat. Y", "x", "xfeaty"},
		{"X ft. Y", "x", "xfty"},
		{"X featuring Y", "x", "xfeaturingy"},
		{"X (feat. Y)", "x", "x"},
		{"X [ft. Y]", "x", "x"},
		{"AC/DC", "acdc", "acdc"},
		{"Sufjan  Stevens", "sufjanstevens", "sufjanstevens"},
		{"Röyksopp", "royksopp", "royksopp"},
		{"Mø", "mo", "mo"},
		{"MO", "mo", "mo"},
		{"Beyoncé", "beyonce", "beyonce"},
		{"Tyler, The Creator", "tylerthecreator", "tylerthecreator"},
		{"The Nationals", "nationals", "thenationals"},
		{"Theatre of Tragedy", "theatreoftragedy", "theatreoftragedy"},
		{"Feathers", "feathers", "feathers"},
		{"Straße", "strasse", "strasse"},
		{"STRASSE", "strasse", "strasse"},
		{"Ørsted", "orsted", "orsted"},
		{"Æon Flux", "aeonflux", "aeonflux"},
		{"Œdipus", "oedipus", "oedipus"},
		{"Łódź", "lodz", "lodz"},
		{"Đorđe", "dorde", "dorde"},
		{"Ðorð", "dord", "dord"},
		{"e\u0301", "e", "e"},
		{"a\u0308\u0301", "a", "a"},
		{"!!!", "!!!", "!!!"},
		{"???", "???", "???"},
		{"🎵🎶", "🎵🎶", "🎵🎶"},
		{"   ", "   ", "   "},
		{"", "", ""},
		{"坂本龍一", "坂本龍一", "坂本龍一"},
		{"Кино", "кино", "кино"},
		{"КИНО", "кино", "кино"},
		{"فيروز", "فيروز", "فيروز"},
		{"12345", "12345", "12345"},
		{"Blink-182", "blink182", "blink182"},
		{"Bloodbuzz Ohio", "bloodbuzzohio", "bloodbuzzohio"},
		{"Fake Plastic Trees - Remastered 2009", "fakeplastictreesremastered2009", "fakeplastictrees"},
		{"Get Lucky (feat. Pharrell Williams)", "getlucky", "getlucky"},
		{"Hoppípolla", "hoppipolla", "hoppipolla"},
		{"Song [Live]", "songlive", "song"},
		{"Song [Deluxe Edition]", "songdeluxeedition", "song"},
		{"The Rip", "rip", "therip"},
		{"Rip", "rip", "rip"},
		{"Track - 2011 Remaster (Live)", "track2011remasterlive", "track"},
		{"(Untitled)", "untitled", "(untitled)"},
		{" - Remix", "remix", " - remix"},
		{"Foo_Bar", "foobar", "foobar"},
	}

	for _, tc := range cases {
		if got := SpellingKey(tc.input); got != tc.spelling {
			t.Errorf("SpellingKey(%q) = %q, want %q", tc.input, got, tc.spelling)
		}
		if got := TrackKey(tc.input); got != tc.track {
			t.Errorf("TrackKey(%q) = %q, want %q", tc.input, got, tc.track)
		}
	}
}

func TestSpellingsOfOneArtistShareAKey(t *testing.T) {
	pairs := [][2]string{
		{"The National", "National"},
		{"the national", "The National"},
		{"Sigur Ros", "Sigur Rós"},
		{"Kraftklub", "KRAFTKLUB"},
		{"A & B", "A and B"},
		{"Simon & Garfunkel", "Simon and Garfunkel"},
		{"X feat. Y", "X"},
		{"X ft. Y", "X"},
		{"X featuring Y", "X"},
		{"X (feat. Y)", "X"},
		{"AC/DC", "ACDC"},
		{"Sufjan  Stevens", "Sufjan Stevens"},
		{"Röyksopp", "Royksopp"},
		{"Mø", "MO"},
		{"Beyoncé", "Beyonce"},
		{"Tyler, The Creator", "Tyler The Creator"},
	}
	for _, p := range pairs {
		if SpellingKey(p[0]) != SpellingKey(p[1]) {
			t.Errorf("SpellingKey(%q)=%q != SpellingKey(%q)=%q", p[0], SpellingKey(p[0]), p[1], SpellingKey(p[1]))
		}
	}
}

func TestDifferentArtistsKeepDifferentKeys(t *testing.T) {
	pairs := [][2]string{
		{"The National", "The Nationals"},
		{"Low", "Lowe"},
		{"Theatre of Tragedy", "Atre of Tragedy"},
		{"Feathers", "Hers"},
		{"!!!", "???"},
	}
	for _, p := range pairs {
		if SpellingKey(p[0]) == SpellingKey(p[1]) {
			t.Errorf("SpellingKey(%q) == SpellingKey(%q) == %q", p[0], p[1], SpellingKey(p[0]))
		}
	}
}

func TestTrackKeyKeepsLeadingThe(t *testing.T) {
	if TrackKey("The Rip") == TrackKey("Rip") {
		t.Errorf("TrackKey(%q) should differ from TrackKey(%q)", "The Rip", "Rip")
	}
}
