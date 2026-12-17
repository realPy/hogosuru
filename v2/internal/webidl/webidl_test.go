package webidl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	defs, err := Parse(`
/* block
   comment */
[Exposed=(Window,Worker), X="]"]
interface A : B {
  constructor(optional AInit init = {});
  const unsigned long long MAX = 0xFF; // legacy
  [CEReactions] attribute [LegacyNullToEmptyString] DOMString? name;
  static readonly attribute Promise<(A or sequence<long>)?> p;
  getter any (unsigned long i);
  undefined _any((Node or DOMString)... nodes, optional unrestricted double x = -1.5);
  stringifier;
  iterable<DOMString, A>;
};
partial dictionary D { required boolean a; DOMString s = "x"; sequence<D> l = []; };
enum E { "", "a-b", };
A includes M;
callback F = undefined (A a);
typedef (long or A) T;
interface mixin M { attribute DOMString margin-top; };`)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, d := range defs {
		fmt.Fprintf(&b, "%s %s %s %v %q %s\n", d.Kind, d.Name, d.Inherits, d.Partial, d.Values, d.Type)
		for _, m := range d.Members {
			fmt.Fprintf(&b, "\t%s|%s|%s\n", m, m.Value, m.Comment)
		}
	}
	want := `interface A B false [] ()
	constructor(optional AInit init = {})||
	const unsigned long long MAX = 0xFF|0xFF|legacy
	attribute DOMString? name||
	static readonly attribute Promise<(A or sequence<long>)?> p||
	getter any(unsigned long i)||
	undefined any((Node or DOMString)... nodes, optional unrestricted double x = -1.5)||
	stringifier DOMString()||
	iterable<DOMString, A> ||
dictionary D  true [] ()
	boolean a||
	DOMString s|"x"|
	sequence<D> l|[]|
enum E  false ["" "a-b"] ()
includes A M false [] ()
callback F  false [] ()
	undefined(A a)||
typedef T  false [] (long or A)
mixin M  false [] ()
	attribute DOMString margin-top||
`
	if b.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", b.String(), want)
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{"interface A {", "interface A { long }; ", "\n\nenum E { \"a };", "A foo B;", "[X"} {
		if d, err := Parse(src); err == nil {
			t.Errorf("%q: expected an error, got %v", src, d)
		}
	}
}

// WEBREF may designate a checkout of @webref/idl, to check every specification.
func TestFiles(t *testing.T) {
	dir := os.Getenv("WEBREF")
	if dir == "" {
		dir = "../webref"
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.idl"))
	if len(files) == 0 {
		t.Fatal("no file")
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if defs, err := Parse(string(src)); err != nil || len(defs) == 0 {
			t.Errorf("%s: %d definitions, %v", f, len(defs), err)
		}
	}
}
