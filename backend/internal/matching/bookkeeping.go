package matching

import (
	"fmt"
	"slices"
)

func WasAsked(sources []string, source string) bool {
	return slices.Contains(sources, source)
}

func WithSource(sources []string, source string) []string {
	if slices.Contains(sources, source) {
		return slices.Clone(sources)
	}
	return append(slices.Clone(sources), source)
}

func WasAskedSQL(column, placeholder string) string {
	return fmt.Sprintf("%s = ANY(%s)", placeholder, column)
}

func WithSourceSQL(column, placeholder string) string {
	return fmt.Sprintf(
		"CASE WHEN %s = ANY(%s) THEN %s ELSE array_append(%s, %s) END",
		placeholder, column, column, column, placeholder,
	)
}
