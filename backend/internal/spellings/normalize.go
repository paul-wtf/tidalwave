package spellings

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

var (
	undecomposed = strings.NewReplacer(
		"ø", "o",
		"æ", "ae",
		"œ", "oe",
		"ł", "l",
		"đ", "d",
		"ð", "d",
	)
	featuringRe     = regexp.MustCompile(`\s*[(\[]?\s*\b(?:feat|ft|featuring)\b\.?\s.*$`)
	leadingTheRe    = regexp.MustCompile(`^\s*the\s+`)
	versionSuffixRe = regexp.MustCompile(`\s+-\s+.*$|\s*[(\[].*$`)
	notALetterRe    = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

func casefold(s string) string {
	return cases.Fold().String(s)
}

func fold(name string) string {
	nfkd := norm.NFKD.String(name)
	var b strings.Builder
	b.Grow(len(nfkd))
	for i := 0; i < len(nfkd); {
		_, size := utf8.DecodeRuneInString(nfkd[i:])
		if norm.NFKD.PropertiesString(nfkd[i:]).CCC() == 0 {
			b.WriteString(nfkd[i : i+size])
		}
		i += size
	}
	return undecomposed.Replace(casefold(b.String()))
}

func SpellingKey(name string) string {
	folded := featuringRe.ReplaceAllString(fold(name), "")
	folded = leadingTheRe.ReplaceAllString(strings.ReplaceAll(folded, "&", " and "), "")
	if key := notALetterRe.ReplaceAllString(folded, ""); key != "" {
		return key
	}
	return casefold(name)
}

func TrackKey(title string) string {
	folded := versionSuffixRe.ReplaceAllString(fold(title), "")
	if key := notALetterRe.ReplaceAllString(folded, ""); key != "" {
		return key
	}
	return casefold(title)
}
