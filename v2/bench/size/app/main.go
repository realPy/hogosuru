//go:build js && wasm

// Command app is a small complete application, a list of tasks with two pages:
// router, components, tags, signals and list.
package main

import (
	"strconv"

	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/ui"
)

type task struct {
	id   int
	text string
	done bool
}

var (
	tasks  = signal.NewFunc([]task{}, nil)
	router = ui.NewRouter(ui.Hash)
)

type frame struct {
	Main dom.HTMLElement      `hogosuru:"main"`
	Left *signal.Memo[string] `hogosuru:"footer"`
}

func (f *frame) Mount(c *ui.Context) error {
	f.Left = signal.Computed(func() string {
		n := 0
		for _, t := range tasks.Get() {
			if !t.done {
				n++
			}
		}
		return strconv.Itoa(n) + " left"
	})
	return c.Render(`<div><nav><a href="#/">Tasks</a> <a href="#/about">About</a></nav><main></main><footer></footer></div>`, f)
}

func (f *frame) Outlet() ui.Host { return f.Main.Element }

type home struct {
	Form dom.HTMLFormElement    `hogosuru:"form" on:"submit:Add"`
	Text *signal.Signal[string] `hogosuru:"input" prop:"value"`
	List dom.HTMLUListElement   `hogosuru:"ul"`
	last int
}

func (h *home) Add(e dom.SubmitEvent) {
	e.PreventDefault()
	if text := h.Text.Get(); text != "" {
		id := 0
		for _, t := range tasks.Peek() {
			id = max(id, t.id)
		}
		tasks.Update(func(l []task) []task { return append(l, task{id: id + 1, text: text}) })
		h.Text.Set("")
	}
}

func (h *home) Mount(c *ui.Context) error {
	if err := c.Render(`<section><form><input placeholder="To do"><button>Add</button></form><ul></ul></section>`, h); err != nil {
		return err
	}
	l := ui.NewList[task, int](`<li $><span $><!--$--></span> <button $>x</button></li>`)
	l.Attr(0, "class", func(t task) string {
		if t.done {
			return "done"
		}
		return ""
	})
	l.Text(2, func(t task) string { return t.text })
	l.On(1, "click", func(t task, _ dom.Event) {
		change(t.id, func(t *task) bool { t.done = !t.done; return true })
	})
	l.On(3, "click", func(t task, _ dom.Event) { change(t.id, func(*task) bool { return false }) })
	return l.Mount(c, h.List, func(t task) int { return t.id }, tasks.Get)
}

// change applies f to a task, and deletes it if f returns false.
func change(id int, f func(*task) bool) {
	var list []task
	for _, t := range tasks.Peek() {
		if t.id != id || f(&t) {
			list = append(list, t)
		}
	}
	tasks.Set(list)
}

func main() {
	router.Layout = &frame{}
	router.Handle("/", func(ui.Route) ui.Component { return &home{} })
	router.Handle("/about", func(ui.Route) ui.Component {
		return ui.Func(func(c *ui.Context) error { return c.Render("<p>Made with hogosuru</p>") })
	})
	if err := router.Start(dom.Doc().Body()); err != nil {
		panic(err)
	}
	select {}
}
