package matching

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/cases"
)

const (
	// Relative to the artist's strongest tag (100); below 20 is usually one listener's opinion.
	MinTagWeight = 20
	MaxTags      = 5
)

type WeightedTag struct {
	Name   string
	Weight int
}

var nonGenreTags = map[string]bool{
	"seen live":            true,
	"favorites":            true,
	"favourites":           true,
	"favorite":             true,
	"favourite":            true,
	"favorite artists":     true,
	"favourite artists":    true,
	"love":                 true,
	"awesome":              true,
	"beautiful":            true,
	"all":                  true,
	"under 2000 listeners": true,
	"spotify":              true,
	"female vocalists":     true,
	"female vocalist":      true,
	"male vocalists":       true,
	"male vocalist":        true,
	"american":             true,
	"usa":                  true,
	"british":              true,
	"uk":                   true,
	"english":              true,
	"german":               true,
	"french":               true,
	"swedish":              true,
	"canadian":             true,
	"australian":           true,
	"japanese":             true,
}

var yearOrDecade = regexp.MustCompile(`^(?:\p{Nd}{4}|(?:\p{Nd}{2})?\p{Nd}0)s?$`)

func squash(name string) string {
	folded := cases.Fold().String(name)
	var b strings.Builder
	b.Grow(len(folded))
	for _, r := range folded {
		if isWordRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func PickGenres(artist string, tags []WeightedTag) []string {
	ownName := squash(artist)
	genres := make([]string, 0, MaxTags)
	for _, t := range tags {
		tag := strings.ToLower(strings.TrimSpace(t.Name))
		if t.Weight < MinTagWeight ||
			tag == "" ||
			slices.Contains(genres, tag) ||
			nonGenreTags[tag] ||
			yearOrDecade.MatchString(tag) ||
			squash(tag) == ownName {
			continue
		}
		genres = append(genres, tag)
		if len(genres) == MaxTags {
			break
		}
	}
	return genres
}
