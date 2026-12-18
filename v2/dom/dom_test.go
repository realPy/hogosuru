//go:build js && wasm

package dom_test

import (
	"strings"
	"testing"
	"time"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		ok(t, err)
		return v
	}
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

// parse returns a <div> with the given content, released after the test, which
// fails if it leaks other refs.
func parse(t *testing.T, html string) dom.HTMLDivElement {
	t.Helper()
	dom.Doc().Body() // belongs to the document, for ever
	refs := core.LiveRefs()
	div := dom.NewDiv()
	ok(t, div.SetInnerHTML(html))
	ok(t, dom.Doc().Body().Append(div))
	t.Cleanup(func() {
		ok(t, div.Remove())
		div.Release()
		if n := core.LiveRefs(); n != refs {
			t.Errorf("refs: %d -> %d", refs, n)
		}
	})
	return div
}

func TestAttributes(t *testing.T) {
	div := parse(t, `<a href="/x" id="l" hidden>link</a><input type="checkbox" disabled maxlength="5"><p></p>`)
	a, found := dom.As[dom.HTMLAnchorElement](div.FirstElementChild())
	eq(t, found, true)
	eq(t, a.ID(), "l")
	eq(t, a.Pathname(), "/x")
	eq(t, a.TextContent(), "link")
	eq(t, a.Hidden(), true)
	ok(t, a.SetHidden(false))
	eq(t, a.Hidden(), false)
	ok(t, a.SetAttribute("hidden", "until-found"))
	eq(t, a.Hidden(), true)
	eq(t, a.NodeType(), dom.NodeElementNode)

	in, found := dom.As[dom.HTMLInputElement](a.NextElementSibling())
	eq(t, found, true)
	eq(t, in.Type(), "checkbox")
	eq(t, in.Disabled(), true)
	eq(t, in.MaxLength(), 5)
	ok(t, in.SetChecked(true))
	eq(t, in.Checked(), true)
	_, set := in.SelectionStart() // null for a checkbox
	eq(t, set, false)
	ok(t, in.SetType("text"))
	ok(t, in.SetValue("héllo"))
	ok(t, in.SetRangeTextWith("J", 0, 1, dom.SelectionModeEnd))
	eq(t, in.Value(), "Jéllo")
	n, set := in.SelectionStart()
	eq(t, set, true)
	eq(t, n, 1)
	eq(t, in.Validity().Valid(), true)

	_, found = dom.As[dom.HTMLInputElement](a)
	eq(t, found, false)
	_, found = dom.As[dom.HTMLElement](div.ParentNode())
	eq(t, found, true)
	_, found = dom.As[dom.Node](in.List())
	eq(t, found, false) // null

	// A browser without the attribute gives the zero value.
	ok(t, a.Ref.Set(core.N("download"), core.String("f")))
	eq(t, a.Download(), "f")
}

func TestMethods(t *testing.T) {
	div := parse(t, `<ul><li class="a b">1</li><li>2</li></ul>`)
	ul := must[dom.Element](t)(div.QuerySelector("ul"))
	defer ul.Release()
	none := must[dom.Element](t)(div.QuerySelector("table"))
	eq(t, none.IsNull(), true)
	if _, err := div.QuerySelector("!"); err == nil || !strings.Contains(err.Error(), "SyntaxError") {
		t.Fatalf("got %v", err)
	}

	li, b := dom.NewLi(), dom.NewB()
	defer li.Release()
	defer b.Release()
	ok(t, b.Append(dom.Str("bold")))
	ok(t, li.Append(dom.Str("3 "), b))
	ok(t, ul.AppendChild(li))
	ok(t, ul.InsertBefore(li, ul.FirstChild()))
	ok(t, ul.InsertBefore(li, nil))
	eq(t, ul.TextContent(), "123 bold")

	items := must[dom.NodeList](t)(div.QuerySelectorAll("li"))
	defer items.Release()
	text := ""
	for i, n := range items.All() {
		e, _ := dom.As[dom.Element](n)
		ok(t, e.SetAttribute("data-i", string(rune('0'+i))))
		text += n.TextContent()
	}
	eq(t, text, "123 bold")
	v, found, err := li.GetAttribute("data-i")
	ok(t, err)
	eq(t, v, "2")
	eq(t, found, true)
	_, found, err = li.GetAttribute("nope")
	ok(t, err)
	eq(t, found, false)

	first := ul.FirstElementChild()
	classes := ""
	for _, c := range first.ClassList().All() {
		classes += c + ","
	}
	eq(t, classes, "a,b,")
	ok(t, first.ClassList().Add("c", "d"))
	eq(t, must[bool](t)(first.ClassList().Toggle("a")), false)
	eq(t, must[bool](t)(first.ClassList().Toggle("a", false)), false)
	eq(t, first.ClassName(), "b c d")
	eq(t, strings.Join(must[[]string](t)(first.GetAttributeNames()), ","), "class,data-i")

	ok(t, div.Style().SetProperty("width", "120px"))
	r := must[dom.DOMRect](t)(div.GetBoundingClientRect())
	defer r.Release()
	eq(t, r.Width(), 120)
	ok(t, li.ScrollIntoView(dom.ScrollIntoViewOptions{Block: dom.ScrollLogicalPositionCenter}))
}

func TestEvents(t *testing.T) {
	div := parse(t, `<button><i>x</i></button><form><input name="n" value="v"></form>`)
	btn, _ := dom.As[dom.HTMLButtonElement](div.FirstElementChild())
	got := ""
	l := btn.OnClick(func(e dom.PointerEvent) {
		target, _ := dom.As[dom.Element](e.Target())
		current, _ := dom.As[dom.Element](e.CurrentTarget())
		got += target.TagName() + current.TagName()
		if e.ShiftKey() {
			got += "+shift"
		}
		e.PreventDefault()
	})
	icon := btn.FirstElementChild()
	ev := must[dom.MouseEvent](t)(dom.NewMouseEvent("click", dom.MouseEventInit{Bubbles: true, Cancelable: true, ShiftKey: true, ClientX: 12}))
	defer ev.Release()
	eq(t, ev.ClientX(), 12)
	eq(t, must[bool](t)(icon.DispatchEvent(ev)), false)
	eq(t, got, "IBUTTON+shift")
	l.Stop()
	ok(t, btn.Click())
	eq(t, got, "IBUTTON+shift")

	form, _ := dom.As[dom.HTMLFormElement](btn.NextElementSibling())
	submitted := false
	defer form.OnSubmit(func(e dom.SubmitEvent) {
		submitted = true
		ok(t, e.PreventDefault())
	}).Stop()
	ok(t, form.RequestSubmit())
	eq(t, submitted, true)
	for _, e := range form.All() {
		in, _ := dom.As[dom.HTMLInputElement](e)
		eq(t, in.Name(), "n")
	}

	ce := must[dom.CustomEvent](t)(dom.NewCustomEvent("x", dom.CustomEventInit{Detail: core.String("payload")}))
	defer ce.Release()
	eq(t, must[string](t)(ce.Detail().Text()), "payload")
}

func TestOptions(t *testing.T) {
	parse(t, "")
	e := must[dom.PointerEvent](t)(dom.NewPointerEvent("pointerdown", dom.PointerEventInit{Width: dom.Ptr(0.0), PointerType: "pen"}))
	defer e.Release()
	eq(t, e.Width(), 0)
	eq(t, e.Height(), 1) // the default value
	eq(t, e.PointerType(), "pen")
}

func TestWindow(t *testing.T) {
	parse(t, "")
	s, err := dom.Win().LocalStorage()
	ok(t, err)
	ok(t, s.SetItem("k", "v"))
	v, found, err := s.GetItem("k")
	ok(t, err)
	eq(t, v, "v")
	eq(t, found, true)
	ok(t, s.Clear())
	s.Release()
	eq(t, dom.Win().Location().Protocol(), "http:")
	dom.Win().Location().Release()
	dom.Win().Document().Release()

	ch := make(chan float64, 1)
	ok(t, dom.Win().RequestAnimationFrame(func(t float64) { ch <- t }))
	select {
	case ms := <-ch:
		if ms <= 0 {
			t.Fatal(ms)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no frame")
	}
}

func TestPromise(t *testing.T) {
	parse(t, "")
	ctor := must[core.Ref](t)(core.Global.Get(core.N("Blob")))
	defer ctor.Release()
	blob := dom.Wrap[dom.Blob](must[core.Ref](t)(ctor.New(core.Array(core.String("héo")))))
	defer blob.Release()
	eq(t, blob.Size(), 4)
	eq(t, must[string](t)(must[dom.Promise[string]](t)(blob.Text()).Await()), "héo")
	eq(t, string(must[[]byte](t)(must[dom.Promise[[]byte]](t)(blob.ArrayBuffer()).Await())), "héo")
}

func TestNullPanics(t *testing.T) {
	defer func() {
		if r, _ := recover().(string); !strings.Contains(r, "dom: id: TypeError") {
			t.Fatalf("got %q", r)
		}
	}()
	dom.Element{}.ID()
}
