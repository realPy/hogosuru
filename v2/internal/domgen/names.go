package main

import (
	"go/token"
	"strings"
)

// split cuts a camelCase, kebab-case or SNAKE_CASE name in words.
func split(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == ' ' || r == '/' || r == '.' }) {
		if strings.ToUpper(part) == part && strings.Contains(s, "_") {
			out = append(out, strings.ToLower(part))
			continue
		}
		start := 0
		for i := 1; i < len(part); i++ {
			if isUpper(part[i]) && (!isUpper(part[i-1]) || i+1 < len(part) && isLower(part[i+1])) {
				out = append(out, part[start:i])
				start = i
			}
		}
		out = append(out, part[start:])
	}
	return out
}

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }

func title(w string) string {
	w = strings.ToUpper(w[:1]) + w[1:]
	if i := initialisms[w]; i != "" {
		return i
	}
	return w
}

// export returns the exported Go name of s.
func export(s string) string {
	var b strings.Builder
	for _, w := range split(s) {
		b.WriteString(title(w))
	}
	return b.String()
}

// param returns a Go name for an argument.
func param(s string) string {
	s = strings.ReplaceAll(s, "-", "_")
	if token.IsKeyword(s) || s == "o" || s == "args" || s == "string" || s == "len" || s == "append" || s == "core" {
		return s + "_"
	}
	return s
}

// exportEvent returns the Go name of an event such as "pointerdown", and
// whether all of its words are known.
func exportEvent(s string) (string, bool) {
	if strings.ToLower(s) != s {
		return export(s), true
	}
	// best[i] is the shortest list of words making s[:i].
	best := make([][]string, len(s)+1)
	best[0] = []string{}
	for i := 1; i <= len(s); i++ {
		for j := 0; j < i; j++ {
			if best[j] != nil && words[s[j:i]] && (best[i] == nil || len(best[j])+1 < len(best[i])) {
				best[i] = append(append([]string{}, best[j]...), s[j:i])
			}
		}
	}
	if best[len(s)] == nil {
		return title(s), false
	}
	return export(strings.Join(best[len(s)], "-")), true
}
