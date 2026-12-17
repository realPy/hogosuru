package ui

import (
	"fmt"
	"testing"
)

func TestFind(t *testing.T) {
	var patterns []pattern
	for _, s := range []string{"/", "/user/{id}", "/{any}/edit", "/user/new", "/files/{path...}", "/user/{id}/{tab}", "/{rest...}"} {
		patterns = append(patterns, parsePattern(s))
	}
	for path, want := range map[string]string{
		"/":                    "[] []",
		"":                     "[] []",
		"/user/3":              "[user {id}] [id 3]",
		"/user/3/":             "[user {id}] [id 3]",
		"/user/new":            "[user new] []",
		"/user/edit":           "[user {id}] [id edit]",
		"/x/edit":              "[{any} edit] [any x]",
		"/user/a%2Fb%20%C3%A9": "[user {id}] [id a/b é]",
		"/user/3/posts?x=1":    "[user {id} {tab}] [id 3 tab posts]",
		"/files":               "[files {path...}] [path ]",
		"/files/a/b%20c":       "[files {path...}] [path a/b c]",
		"/nope":                "[{rest...}] [rest nope]",
	} {
		p, r := find(patterns, path)
		if got := fmt.Sprint(p.segments, r.params); got != want {
			t.Errorf("%s: got %s, want %s", path, got, want)
		}
	}
	if p, _ := find(patterns[1:2], "/user"); p != nil {
		t.Error("unexpected match")
	}
}

func TestQuery(t *testing.T) {
	_, r := find(nil, "/x?a=1&b=c+d%26&%C3%A9=%zz")
	if r.Path != "/x" || r.Query("a") != "1" || r.Query("b") != "c d&" || r.Query("é") != "%zz" || r.Query("z") != "" {
		t.Errorf("%+v", r)
	}
}

func TestMalformed(t *testing.T) {
	for _, s := range []string{"/{", "/{}", "/{...}", "/{a...}/b", "/{a"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: expected a panic", s)
				}
			}()
			parsePattern(s)
		}()
	}
	if !parsePattern("/a/{b}").same(parsePattern("a/{c}/")) || parsePattern("/a/{b}").same(parsePattern("/b/{b}")) {
		t.Error("same")
	}
}
