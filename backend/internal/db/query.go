package db

import (
	"fmt"
	"strings"
)

type WhereBuilder struct {
	clauses []string
	args    []any
}

func (w *WhereBuilder) Add(clause string, args ...any) {
	var b strings.Builder
	argIdx := 0
	for i := 0; i < len(clause); i++ {
		if clause[i] == '?' && argIdx < len(args) {
			w.args = append(w.args, args[argIdx])
			fmt.Fprintf(&b, "$%d", len(w.args))
			argIdx++
		} else {
			b.WriteByte(clause[i])
		}
	}
	w.clauses = append(w.clauses, b.String())
}

func (w *WhereBuilder) Arg(v any) string {
	w.args = append(w.args, v)
	return fmt.Sprintf("$%d", len(w.args))
}

func (w *WhereBuilder) SQL() string {
	if len(w.clauses) == 0 {
		return "TRUE"
	}
	return strings.Join(w.clauses, " AND ")
}

func (w *WhereBuilder) Args() []any {
	return w.args
}
