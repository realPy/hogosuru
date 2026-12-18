//go:build js && wasm

// Command todo is a list of tasks kept in the browser, on two pages: router,
// layout, loader, keyed list, tags and IndexedDB.
package main

import (
	"strconv"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/storage"
	"github.com/realPy/hogosuru/v2/ui"
)

// Task is kept in IndexedDB; hogogen writes what storage needs from the tag.
type Task struct {
	ID   int `indexeddb:"store=tasks,version=1,keypath=id,autoincrement"`
	Text string
	Done bool
}

var (
	db     *storage.DB
	tasks  = signal.NewFunc[[]Task](nil, nil) // NewFunc: a slice is not comparable
	router = ui.NewRouter(ui.Hash)
)

// frame surrounds the pages, and stays when the page changes.
type frame struct {
	Main dom.HTMLElement      `hogosuru:"main"`
	Left *signal.Memo[string] `hogosuru:"footer"`
}

func (f *frame) Mount(c *ui.Context) error {
	f.Left = signal.Computed(func() string {
		n := 0
		for _, t := range tasks.Get() {
			if !t.Done {
				n++
			}
		}
		return strconv.Itoa(n) + " left"
	})
	return c.Render(`<div><nav><a href="#/">Tasks</a> · <a href="#/about">About</a></nav><main></main><footer></footer></div>`, f)
}

func (f *frame) Outlet() ui.Host { return f.Main.Element }

type home struct {
	Form dom.HTMLFormElement    `hogosuru:"form" on:"submit:Add"`
	Text *signal.Signal[string] `hogosuru:"input" prop:"value"` // follows what is typed
	List dom.HTMLUListElement   `hogosuru:"ul"`
}

// Load reads the tasks before the page is shown. It runs in a goroutine: it
// may wait for the database.
func (h *home) Load(ui.Route) error {
	list, err := storage.In[Task](db).All()
	if err != nil {
		return err
	}
	tasks.Set(list)
	return nil
}

func (h *home) Mount(c *ui.Context) error {
	if err := c.Render(`<section><form><input placeholder="To do" required> <button>Add</button></form><ul></ul></section>`, h); err != nil {
		return err
	}
	// One <li> by task. The slots are the elements marked $, and the texts
	// marked <!--$-->, numbered in their order.
	l := ui.NewList[Task, int](`<li $><label><input type="checkbox" $> <!--$--></label> <button $>Delete</button></li>`)
	l.Attr(0, "class", func(t Task) string {
		if t.Done {
			return "done"
		}
		return ""
	})
	l.Attr(1, "checked", func(t Task) string {
		if t.Done {
			return "checked"
		}
		return ""
	})
	l.Text(2, func(t Task) string { return t.Text })
	l.On(1, "change", func(t Task, _ dom.Event) {
		t.Done = !t.Done
		save(t)
	})
	l.On(3, "click", func(t Task, _ dom.Event) { remove(t.ID) })
	return l.Mount(c, h.List, func(t Task) int { return t.ID }, tasks.Get)
}

// Add is called by the event submit of the form.
func (h *home) Add(e dom.SubmitEvent) {
	e.PreventDefault()
	t := Task{Text: h.Text.Peek()}
	h.Text.Set("")
	// An event must not wait: the database is used from a goroutine.
	go func() {
		if err := storage.In[Task](db).Add(&t); err != nil { // sets t.ID
			println(err.Error())
			return
		}
		tasks.Update(func(l []Task) []Task { return append(append([]Task(nil), l...), t) })
	}()
}

func save(t Task) {
	go func() {
		if err := storage.In[Task](db).Put(t); err != nil {
			println(err.Error())
			return
		}
		tasks.Update(func(l []Task) []Task {
			l = append([]Task(nil), l...)
			for i := range l {
				if l[i].ID == t.ID {
					l[i] = t
				}
			}
			return l
		})
	}()
}

func remove(id int) {
	go func() {
		if err := storage.In[Task](db).Delete(core.Int(id)); err != nil {
			println(err.Error())
			return
		}
		tasks.Update(func(l []Task) []Task {
			var kept []Task
			for _, t := range l {
				if t.ID != id {
					kept = append(kept, t)
				}
			}
			return kept
		})
	}()
}

func main() {
	var err error
	if db, err = storage.Open("todo", Task{}); err != nil { // main may wait
		panic(err)
	}
	router.Layout = &frame{}
	router.Handle("/", func(ui.Route) ui.Component { return &home{} })
	router.Handle("/about", func(ui.Route) ui.Component {
		return ui.Func(func(c *ui.Context) error {
			return c.Render(`<p>Made with hogosuru. The tasks stay in this browser.</p>`)
		})
	})
	if err := router.Start(dom.Doc().Body()); err != nil {
		panic(err)
	}
	select {}
}
