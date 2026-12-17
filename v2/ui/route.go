package ui

import "strings"

// Route is a page requested by the user.
type Route struct {
	Path   string // without the query, starting with /
	query  string
	params []string // name, value...
}

// Param returns the value of a parameter of the pattern.
func (r Route) Param(name string) string {
	for i := 0; i < len(r.params); i += 2 {
		if r.params[i] == name {
			return r.params[i+1]
		}
	}
	return ""
}

// Query returns a value of the query, empty if it is missing.
func (r Route) Query(name string) string {
	for _, kv := range strings.Split(r.query, "&") {
		k, v, _ := strings.Cut(kv, "=")
		if unescape(strings.ReplaceAll(k, "+", " ")) == name {
			return unescape(strings.ReplaceAll(v, "+", " "))
		}
	}
	return ""
}

// unescape decodes %xx; package net/url would triple the size of a program.
func unescape(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			h, l := hex(s[i+1]), hex(s[i+2])
			if h >= 0 && l >= 0 {
				b = append(b, byte(h<<4|l))
				i += 2
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}

func hex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

type pattern struct {
	segments []string
	rank     string // the greater, the more specific
	build    func(Route) Component
}

func segments(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func parsePattern(s string) pattern {
	p := pattern{segments: segments(s)}
	for i, seg := range p.segments {
		switch {
		case !strings.HasPrefix(seg, "{"):
			p.rank += "3"
		case !strings.HasSuffix(seg, "}") || len(seg) < 3 || seg == "{...}":
			panic("ui: malformed route " + s)
		case strings.HasSuffix(seg, "...}"):
			if i != len(p.segments)-1 {
				panic("ui: " + seg + " must end the route " + s)
			}
			p.rank += "1"
			return p
		default:
			p.rank += "2"
		}
	}
	p.rank += "4" // the end of the path: "/" before "/{rest...}"
	return p
}

// same reports whether two patterns match the same paths.
func (p pattern) same(q pattern) bool {
	if p.rank != q.rank {
		return false
	}
	for i, s := range p.segments {
		if p.rank[i] == '3' && s != q.segments[i] {
			return false
		}
	}
	return true
}

func (p pattern) match(path []string) (params []string, ok bool) {
	for i, seg := range p.segments {
		if p.rank[i] == '1' {
			rest := make([]string, 0, len(path))
			for _, s := range path[min(i, len(path)):] {
				rest = append(rest, unescape(s))
			}
			return append(params, seg[1:len(seg)-4], strings.Join(rest, "/")), true
		}
		if i >= len(path) {
			return nil, false
		}
		if p.rank[i] == '2' {
			params = append(params, seg[1:len(seg)-1], unescape(path[i]))
		} else if seg != path[i] && seg != unescape(path[i]) {
			return nil, false
		}
	}
	return params, len(path) == len(p.segments)
}

// find returns the most specific pattern matching path.
func find(patterns []pattern, path string) (best *pattern, r Route) {
	path, query, _ := strings.Cut(path, "?")
	r = Route{Path: path, query: query}
	segs := segments(path)
	for i := range patterns {
		p := &patterns[i]
		if best != nil && p.rank <= best.rank {
			continue
		}
		if params, ok := p.match(segs); ok {
			best, r.params = p, params
		}
	}
	return best, r
}
