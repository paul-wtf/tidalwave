package matching

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	MinLengthSec  = 30
	MaxLengthSec  = 3 * 60 * 60
	MaxCandidates = 5
)

type Wanted struct {
	Artist  string
	Artists []string
	Title   string
	Album   *string
}

type TrackCandidate struct {
	Title       string
	Artists     []string
	Albums      []string
	LengthSec   *int
	Score       int
	FullCredits bool
}

var (
	undecomposed      = strings.NewReplacer("ø", "o", "æ", "ae", "œ", "oe", "ł", "l", "đ", "d", "ð", "d")
	creditPart        = regexp.MustCompile(`[(\[][\s\p{Z}]*(?:feat|ft|featuring|with|from)(?:[^\p{L}\p{N}_)\]][^)\]]*)?[)\]]`)
	creditPartAnyCase = regexp.MustCompile(`(?i)` + creditPart.String())
	editionPart       = regexp.MustCompile(`[(\[](?:[^)\]]*[^\p{L}\p{N}_)\]])?(?:deluxe|remaster|remastered|expanded|edition|anniversary|bonus)(?:[^\p{L}\p{N}_)\]][^)\]]*)?[)\]]`)
)

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

func fold(text string) string {
	nfkd := norm.NFKD.String(text)
	var b strings.Builder
	b.Grow(len(nfkd))
	for i, r := range nfkd {
		if norm.NFKD.PropertiesString(nfkd[i:]).CCC() == 0 {
			b.WriteRune(r)
		}
	}
	return undecomposed.Replace(cases.Fold().String(b.String()))
}

func words(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	inWord := false
	needSpace := false
	for _, r := range text {
		if isWordRune(r) {
			if needSpace {
				b.WriteByte(' ')
				needSpace = false
			}
			b.WriteRune(r)
			inWord = true
		} else if inWord {
			needSpace = true
		}
	}
	return b.String()
}

func NameKey(name string) string {
	return words(fold(name))
}

func TitleKey(title string) string {
	return words(creditPart.ReplaceAllString(fold(title), " "))
}

func AlbumKey(album string) string {
	return words(editionPart.ReplaceAllString(creditPart.ReplaceAllString(fold(album), " "), " "))
}

func BareTitle(title string) string {
	stripped := strings.Join(strings.Fields(creditPartAnyCase.ReplaceAllString(title, " ")), " ")
	if stripped == "" {
		return title
	}
	return stripped
}

func SplitArtists(name string) []string {
	var parts []string
	for part := range strings.SplitSeq(name, ", ") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return parts
}

func WantedFor(artist string, artistRaw *string, title string, album *string) Wanted {
	raw := artist
	if artistRaw != nil && *artistRaw != "" {
		raw = *artistRaw
	}
	var names []string
	for _, whole := range [2]string{artist, raw} {
		for _, part := range SplitArtists(whole) {
			if !slices.Contains(names, part) {
				names = append(names, part)
			}
		}
	}
	return Wanted{Artist: artist, Artists: names, Title: title, Album: album}
}

func sharesArtist(ours, theirs []string) bool {
	want := make(map[string]struct{}, len(ours))
	for _, a := range ours {
		want[NameKey(a)] = struct{}{}
	}
	for _, a := range theirs {
		if _, ok := want[NameKey(a)]; ok {
			return true
		}
	}
	return false
}

func Accepts(wanted Wanted, c TrackCandidate) bool {
	if c.LengthSec == nil || *c.LengthSec < MinLengthSec || *c.LengthSec > MaxLengthSec {
		return false
	}
	if TitleKey(c.Title) != TitleKey(wanted.Title) {
		return false
	}
	if !sharesArtist(wanted.Artists, c.Artists) {
		return false
	}
	if wanted.Album != nil {
		wantAlbum := AlbumKey(*wanted.Album)
		for _, a := range c.Albums {
			if AlbumKey(a) == wantAlbum {
				return true
			}
		}
		return false
	}
	if len(wanted.Artists) > 1 {
		if !c.FullCredits {
			return false
		}
		credited := make(map[string]struct{}, len(c.Artists))
		for _, a := range c.Artists {
			credited[NameKey(a)] = struct{}{}
		}
		for _, a := range wanted.Artists {
			if _, ok := credited[NameKey(a)]; !ok {
				return false
			}
		}
		return true
	}
	return true
}

func PickLength(wanted Wanted, candidates []TrackCandidate) (int, bool) {
	best := slices.Clone(candidates)
	slices.SortStableFunc(best, func(a, b TrackCandidate) int {
		return cmp.Compare(b.Score, a.Score)
	})
	if len(best) > MaxCandidates {
		best = best[:MaxCandidates]
	}

	var lengths []int
	counts := make(map[int]int, len(best))
	top := 0
	for _, c := range best {
		if Accepts(wanted, c) && c.LengthSec != nil {
			l := *c.LengthSec
			lengths = append(lengths, l)
			counts[l]++
			if counts[l] > top {
				top = counts[l]
			}
		}
	}
	for _, l := range lengths {
		if counts[l] == top {
			return l, true
		}
	}
	return 0, false
}

func AcceptsAlbum(wantedArtists []string, album, cTitle string, cArtists []string) bool {
	return AlbumKey(cTitle) == AlbumKey(album) && sharesArtist(wantedArtists, cArtists)
}
