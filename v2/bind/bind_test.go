//go:build js && wasm

package bind_test

import (
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
)

const page = `
<div id="div1" class="toto">first</div>
<div id="oups">divs <b>x</b></div>
<button id="press">Press</button><button class="inner">Inner</button>
<h1>H1 1</h1><h1>H1 2</h1><h2>H2 1</h2>
<table><thead></thead><tbody></tbody></table>
<ul><li class="row"><i>a</i></li><li class="row"><i>b</i></li></ul>
<form><input id="name" value="ada"><input type="checkbox" checked></form>
<footer><a href="#">link</a></footer>`

// Window has the tags of the documentation of v1.
type Window struct {
	First   dom.HTMLDivElement            `hogosuru:"div:nth-of-type(1)"`
	Oups    dom.HTMLDivElement            `hogosuru:"#oups"`
	Divs    []dom.HTMLDivElement          `hogosuru:"[]"`
	Titles  []dom.HTMLHeadingElement      `hogosuru:"[]"`
	H1s     []dom.HTMLHeadingElement      `hogosuru:"[]:1"`
	Heads   []dom.HTMLTableSectionElement `hogosuru:"[]:head"`
	Firsts  []dom.HTMLLIElement           `hogosuru:"[]:first-child"`
	Press   dom.HTMLButtonElement         `hogosuru:"#press" on:"click:Click, focusin:Focus"`
	Inner   []dom.HTMLButtonElement       `hogosuru:"[]button.inner" on:"click:Click"`
	Missing dom.HTMLElement               `hogosuru:"#missing" optional:"true" on:"click:Click"`
	Rows    []Row                         `hogosuru:"[]li.row"`
	Footer  Footer                        `hogosuru:"footer"`
	clicks  int
}

func (w *Window) Click(dom.PointerEvent) { w.clicks++ }
func (w *Window) Focus(dom.FocusEvent)   {}

type Row struct {
	Label dom.HTMLElement `hogosuru:"i"`
}

type Footer struct {
	Link dom.HTMLAnchorElement `hogosuru:"a"`
}

type Form struct {
	Title *signal.Signal[string]  `hogosuru:"h1"`
	Count *signal.Signal[int]     `hogosuru:"h2"`
	Upper *signal.Memo[string]    `hogosuru:"#oups b"`
	Name  *signal.Signal[string]  `hogosuru:"#name" prop:"value"`
	Check *signal.Signal[bool]    `hogosuru:"[type=checkbox]" prop:"checked"`
	Busy  *signal.Signal[bool]    `hogosuru:"#press" attr:"disabled"`
	Link  *signal.Signal[string]  `hogosuru:"a" attr:"href"`
	Ratio *signal.Signal[float64] `hogosuru:"#div1" attr:"data-ratio"`
	Size  *signal.Signal[int]     `hogosuru:"#name" prop:"maxLength"`
}

type Wrong struct {
	P dom.HTMLElement `hogosuru:"p.nope"`
}

type WrongType struct {
	E dom.HTMLInputElement `hogosuru:"#oups"`
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func load(t *testing.T) (dom.HTMLDivElement, *core.Scope) {
	refs := core.LiveRefs()
	root, s := dom.NewDiv(), &core.Scope{}
	ok(t, root.SetInnerHTML(page))
	t.Cleanup(func() {
		s.Close()
		root.Release()
		if n := core.LiveRefs(); n != refs {
			t.Errorf("refs: %d -> %d", refs, n)
		}
	})
	return root, s
}

func TestFields(t *testing.T) {
	root, s := load(t)
	var w Window
	ok(t, w.Bind(s, root))
	eq(t, w.First.ID(), "div1")
	eq(t, w.Oups.ID(), "oups")
	eq(t, len(w.Divs), 2)
	eq(t, len(w.Titles), 3)
	eq(t, len(w.H1s), 2)
	eq(t, w.H1s[1].TextContent(), "H1 2")
	eq(t, len(w.Heads), 1)
	eq(t, len(w.Firsts), 1)
	eq(t, w.Missing.IsNull(), true)
	eq(t, w.Rows[1].Label.TextContent(), "b")
	eq(t, w.Footer.Link.TextContent(), "link")
	ok(t, w.Press.Click())
	ok(t, w.Inner[0].Click())
	eq(t, w.clicks, 2)
}

func TestSignals(t *testing.T) {
	root, s := load(t)
	var f Form
	f.Count = signal.New(3)
	f.Size = signal.New(5)
	f.Upper = signal.Computed(func() string { return strings.ToUpper(f.Name.Get()) })
	f.Name = signal.New("bob")
	ok(t, f.Bind(s, root))
	text := func(sel string) string {
		e, err := root.QuerySelector(sel)
		ok(t, err)
		defer e.Release()
		return e.TextContent()
	}
	in, err := root.QuerySelector("#name")
	ok(t, err)
	defer in.Release()
	name := dom.Wrap[dom.HTMLInputElement](in.Ref)

	eq(t, f.Title.Get(), "H1 1") // from the page
	f.Title.Set("Hello")
	eq(t, text("h1"), "Hello")
	eq(t, text("h2"), "3")
	eq(t, name.Value(), "bob") // the signal wins
	eq(t, name.MaxLength(), 5)
	eq(t, text("#oups b"), "BOB")
	eq(t, f.Link.Get(), "#")
	eq(t, f.Check.Get(), true)

	ok(t, name.SetValue("eve")) // as the user would
	ev, err := dom.NewInputEvent("input", dom.InputEventInit{Bubbles: true})
	ok(t, err)
	defer ev.Release()
	_, err = name.DispatchEvent(ev)
	ok(t, err)
	eq(t, f.Name.Get(), "eve")
	eq(t, text("#oups b"), "EVE")

	press, err := root.QuerySelector("#press")
	ok(t, err)
	defer press.Release()
	f.Busy.Set(true)
	has, _ := press.HasAttribute("disabled")
	eq(t, has, true)
	f.Busy.Set(false)
	has, _ = press.HasAttribute("disabled")
	eq(t, has, false)

	s.Close()
	f.Title.Set("ignored")
	eq(t, text("h1"), "Hello")
}

func TestErrors(t *testing.T) {
	root, s := load(t)
	err := new(Wrong).Bind(s, root)
	if err == nil || err.Error() != "bind: field P: no element matches p.nope" {
		t.Fatalf("got %v", err)
	}
	err = new(WrongType).Bind(s, root)
	if err == nil || !strings.Contains(err.Error(), "field E: #oups matches a <div>") {
		t.Fatalf("got %v", err)
	}
}
