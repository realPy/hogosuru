package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func generate(t *testing.T, fields string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	src := `package p
import (
	d "github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
)
type T struct {
` + fields + `
}`
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	err := run(dir)
	out, _ := os.ReadFile(filepath.Join(dir, "hogosuru_gen.go"))
	return string(out), err
}

func TestMistakes(t *testing.T) {
	for fields, want := range map[string]string{
		"A d.HTMLInputElement `hogosuru:\"form > button.ok\"`":            "<button> is a dom.HTMLButtonElement, not a dom.HTMLInputElement",
		"A d.Element `hogosuru:\"a[href\"`":                               "malformed selector",
		"A d.Element `hogosuru:\"\"`":                                     "empty selector",
		"A []d.Element `hogosuru:\"li\"`":                                 "prefix []",
		"A d.Element `hogosuru:\"[]li\"`":                                 "prefix []",
		"A string `hogosuru:\"li\"`":                                      "must be a type of package dom",
		"A d.Element `hogosuru:\"li\" on:\"clik:X\"`":                     "expected \"event:Method\"",
		"A *signal.Signal[string] `hogosuru:\"li\" on:\"click:X\"`":       "for elements",
		"A *signal.Signal[string] `hogosuru:\"a\" attr:\"b\" prop:\"c\"`": "exclude each other",
		"A chan int `indexeddb:\"store=s,keypath=a\"`":                    "type not supported",
		"A int `indexeddb:\"store=s\"`":                                   "no keypath",
		"A int `indexeddb:\"store=s,keypath=a,multi\"`":                   "unknown option",
	} {
		out, err := generate(t, fields)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %s", fields, err, want)
		} else if !strings.Contains(err.Error(), "p.go:7:") {
			t.Errorf("no position in %v", err)
		}
		if out != "" {
			t.Errorf("%s: a file was written", fields)
		}
	}
}

func TestValid(t *testing.T) {
	for _, fields := range []string{
		"A d.HTMLInputElement `hogosuru:\"div input:not([type='x y'])\"`",
		"A d.HTMLInputElement `hogosuru:\"button, input\"`",
		"A d.HTMLElement `hogosuru:\"section > p\"`",
		"A d.Element `hogosuru:\"a[title=']']\"`",
	} {
		if out, err := generate(t, fields); err != nil || !strings.Contains(out, "Bind(") {
			t.Errorf("%s: %v", fields, err)
		}
	}
	if out, err := generate(t, "A int"); err != nil || out != "" {
		t.Errorf("no tag: %q, %v", out, err)
	}
}
