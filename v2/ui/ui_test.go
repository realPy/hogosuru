//go:build js && wasm

package ui_test

import (
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/ui"
)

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

// host returns an element of the page, removed after the test.
func host(t *testing.T) dom.HTMLDivElement {
	h := dom.NewDiv()
	ok(t, dom.Doc().Body().Append(h))
	t.Cleanup(func() { h.Remove(); h.Release() })
	ui.OnError = func(err error) { t.Error(err) }
	return h
}

// mounted gives the Context of a component having nothing else.
func mounted(t *testing.T, h dom.HTMLDivElement, f func(c *ui.Context) error) (unmount func()) {
	t.Helper()
	ok(t, ui.Run(h, ui.Func(func(c *ui.Context) (err error) {
		unmount, err = c.Mount(h, ui.Func(f))
		return err
	})))
	return unmount
}

type Counter struct {
	Root  dom.HTMLParagraphElement `hogosuru:"p"`
	Count *signal.Signal[int]      `hogosuru:"b"`
	Add   dom.HTMLButtonElement    `hogosuru:"button" on:"click:Click"`
}

func (v *Counter) Mount(c *ui.Context) error {
	return c.Render(`<p><b></b> <button>+1</button></p>`, v)
}

func (v *Counter) Click(dom.PointerEvent) { v.Count.Update(func(n int) int { return n + 1 }) }

func TestComponent(t *testing.T) {
	h := host(t)
	for range 2 { // the second time, the template exists
		refs := core.LiveRefs()
		v := &Counter{}
		unmount := mounted(t, h, v.Mount)
		eq(t, h.InnerHTML(), "<p><b>0</b> <button>+1</button></p>")
		ok(t, v.Add.Click())
		ok(t, v.Add.Click())
		eq(t, h.TextContent(), "2 +1")
		unmount()
		unmount()
		eq(t, h.InnerHTML(), "")
		if n := core.LiveRefs(); n > refs+1 { // the template
			t.Fatalf("leak: %d -> %d", refs, n)
		}
	}
}

func TestMountError(t *testing.T) {
	h := host(t)
	err := ui.Run(h, ui.Func(func(c *ui.Context) error {
		ok(t, c.Render("<i>x</i>"))
		return errors.New("no")
	}))
	if err == nil || h.InnerHTML() != "" {
		t.Fatal(err, h.InnerHTML())
	}
}

func TestShow(t *testing.T) {
	h := host(t)
	n := signal.New(0)
	mounts := 0
	unmount := mounted(t, h, func(c *ui.Context) error {
		even := signal.Computed(func() bool { return n.Get()%2 == 0 })
		c.Show(h, func() ui.Component {
			if !even.Get() {
				return nil
			}
			return ui.Func(func(c *ui.Context) error {
				mounts++
				n.Get() // must not be tracked
				return c.Render("<i>even</i>")
			})
		})
		return nil
	})
	eq(t, h.InnerHTML(), "<i>even</i>")
	n.Set(2)
	eq(t, mounts, 1)
	n.Set(3)
	eq(t, h.InnerHTML(), "")
	n.Set(4)
	eq(t, mounts, 2)
	unmount()
	eq(t, h.InnerHTML(), "")
	n.Set(5)
	n.Set(6)
	eq(t, mounts, 2)
}

func TestDefine(t *testing.T) {
	ok(t, ui.Define("x-hello", []string{"name"}, func(e *ui.Element) ui.Component {
		return ui.Func(func(c *ui.Context) error {
			b := dom.NewB()
			c.Scope.Own(b.Ref)
			c.Effect(func() { b.SetTextContent("Hello " + e.Attr("name").Get()) })
			c.Defer(func() { b.Remove() })
			return c.Host.Append(b)
		})
	}))
	h := host(t)
	refs := core.LiveRefs()
	ok(t, h.SetInnerHTML(`<p></p><x-hello name="Ada"></x-hello><x-hello></x-hello>`))
	eq(t, h.TextContent(), "Hello AdaHello ")
	e, err := h.QuerySelector("x-hello")
	ok(t, err)
	ok(t, e.SetAttribute("name", "Bob"))
	eq(t, e.TextContent(), "Hello Bob")
	ok(t, e.RemoveAttribute("name"))
	eq(t, e.TextContent(), "Hello ")
	ok(t, e.SetAttribute("name", "Eve"))
	p, err := h.QuerySelector("p")
	ok(t, err)
	ok(t, p.AppendChild(e)) // moved
	eq(t, h.InnerHTML(), `<p><x-hello name="Eve"><b>Hello Eve</b></x-hello></p><x-hello><b>Hello </b></x-hello>`)
	p.Release()
	e.Release()
	ok(t, h.SetInnerHTML(""))
	eq(t, core.LiveRefs(), refs)
}

type item struct {
	id   int
	name string
}

func TestList(t *testing.T) {
	h := host(t)
	refs := core.LiveRefs()
	items := signal.NewFunc([]item(nil), nil)
	selected := signal.New(0)
	clicked := ""
	l := ui.NewList[item, int](`<p $><b><!--$--></b><i $><u>x</u></i></p>`)
	l.Text(1, func(i item) string { return i.name })
	l.Attr(0, "class", func(i item) string {
		if i.id == selected.Get() {
			return "on"
		}
		return ""
	})
	l.On(2, "click", func(i item, e dom.Event) { clicked += i.name })
	l.On(0, "click", func(i item, e dom.Event) { clicked += "!" })
	unmount := mounted(t, h, func(c *ui.Context) error {
		return l.Mount(c, h, func(i item) int { return i.id }, items.Get)
	})

	// Any sequence of changes gives the right elements, in order, and an item
	// keeps its element.
	r := rand.New(rand.NewPCG(1, 2))
	for step := range 300 {
		var list []item
		for _, id := range r.Perm(12)[:r.IntN(13)] {
			list = append(list, item{id + 1, strconv.Itoa(id + 1 + 100*r.IntN(2))})
		}
		if r.IntN(3) == 0 { // a smaller change
			list = append([]item(nil), items.Peek()...)
			if len(list) > 1 {
				a, b := r.IntN(len(list)), r.IntN(len(list))
				list[a], list[b] = list[b], list[a]
				list = list[:len(list)-r.IntN(2)]
			}
		}
		before := map[string]string{}
		for _, n := range h.Children().All() {
			id, _, _ := n.GetAttribute("data-id")
			before[id] = "kept"
		}
		signal.Batch(func() { items.Set(list); selected.Set(r.IntN(14)) })
		want, got := "", ""
		for _, i := range list {
			class := ""
			if i.id == selected.Get() {
				class = "on"
			}
			want += i.name + class + ","
		}
		i := 0
		for _, n := range h.Children().All() {
			class, _, _ := n.GetAttribute("class")
			got += strings.TrimSuffix(n.TextContent(), "x") + class + ","
			key := strconv.Itoa(list[i].id)
			id, marked, _ := n.GetAttribute("data-id")
			if marked && id != key || before[key] == "kept" && !marked {
				t.Fatalf("step %d: element of %s reused for %s", step, id, key)
			}
			ok(t, n.SetAttribute("data-id", key))
			i++
		}
		if got != want {
			t.Fatalf("step %d: got %s, want %s", step, got, want)
		}
	}

	items.Set([]item{{1, "a"}, {2, "b"}})
	u, err := h.QuerySelector("p:last-child u")
	ok(t, err)
	ok(t, dom.Wrap[dom.HTMLElement](u.Ref).Click())
	eq(t, clicked, "b!")
	u.Release()
	h.Children().Release()
	unmount()
	eq(t, h.InnerHTML(), "")
	eq(t, core.LiveRefs(), refs+1) // the template
}

type frame struct {
	Main  dom.HTMLElement `hogosuru:"main"`
	close bool
}

func (f *frame) Mount(c *ui.Context) error {
	c.Defer(func() { f.close = true })
	return c.Render("<section><main></main></section>", f)
}
func (f *frame) Outlet() ui.Host { return f.Main.Element }

func page(name string) func(ui.Route) ui.Component {
	return func(ui.Route) ui.Component {
		return ui.Func(func(c *ui.Context) error { return c.Render("<i>" + name + c.Route.Param("id") + "</i>") })
	}
}

type slow struct {
	wait    chan error
	mounted bool
}

func (s *slow) Load(ui.Route) error { return <-s.wait }
func (s *slow) Mount(c *ui.Context) error {
	s.mounted = true
	return c.Render("<i>slow</i>")
}

// until waits for what the browser does later.
func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 200 {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout: " + what)
}

func TestRouter(t *testing.T) {
	address := dom.Win().Location().Href()
	for _, mode := range []ui.Mode{ui.Hash, ui.Path} {
		h := host(t)
		f, s := &frame{}, &slow{wait: make(chan error)}
		r := ui.NewRouter(mode)
		r.Base = "/app"
		r.Layout = f
		r.NotFound = page("404")
		r.Handle("/", page("home"))
		r.Handle("/user/{id}", page("user"))
		r.Handle("/slow", func(ui.Route) ui.Component { return s })
		ok(t, dom.Win().History().PushState(core.Null.Arg(), "", "/app"))
		ok(t, r.Start(h))
		text := func() string { return f.Main.TextContent() }
		eq(t, text(), "home")
		ok(t, r.Go("/user/3"))
		eq(t, text(), "user3")
		eq(t, r.Current.Get(), "/user/3")
		want := map[ui.Mode]string{ui.Hash: "/app#/user/3", ui.Path: "/app/user/3"}[mode]
		eq(t, strings.HasSuffix(dom.Win().Location().Href(), want), true)
		ok(t, r.Go("nope"))
		eq(t, text(), "404")
		ok(t, dom.Win().History().Back())
		until(t, "back", func() bool { return text() == "user3" })

		// A link is followed without reloading the program.
		a := dom.NewA()
		ok(t, a.SetHref(r.URL("/user/4")))
		ok(t, h.Append(a))
		ok(t, a.Click())
		until(t, "link", func() bool { return text() == "user4" })
		a.Release()

		// The page stays while the next one loads.
		ok(t, r.Go("/slow"))
		eq(t, text(), "user4")
		ok(t, r.Go("/")) // elsewhere before the end
		s.wait <- nil
		time.Sleep(20 * time.Millisecond)
		eq(t, text(), "home")
		eq(t, s.mounted, false)
		ok(t, r.Go("/slow"))
		failed := false
		ui.OnError = func(error) { failed = true }
		s.wait <- errors.New("no network")
		until(t, "error", func() bool { return failed })
		eq(t, text(), "home")
		ok(t, r.Go("/slow"))
		s.wait <- nil
		until(t, "slow", func() bool { return text() == "slow" })

		r.Stop()
		eq(t, f.close, true)
		eq(t, h.TextContent(), "")
	}
	ok(t, dom.Win().History().ReplaceState(core.Null.Arg(), "", address))
}
