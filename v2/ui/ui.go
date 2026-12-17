//go:build js && wasm

package ui

import (
	"github.com/realPy/hogosuru/v2/bind"
	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
)

// Host is the element in which a component is mounted.
type Host = dom.Element

// OnError receives the errors that cannot be returned, such as the one of a
// page mounted after a navigation. By default, they are printed.
var OnError = func(err error) { println("hogosuru:", err.Error()) }

// Context is the life of a mounted component.
type Context struct {
	// Scope is closed when the component leaves.
	Scope core.Scope
	// Host is the element in which the component is mounted. It belongs to the
	// parent.
	Host Host
	// Route is the current page, for the components of a Router.
	Route  Route
	closed bool
}

// Run mounts the main component of a program.
func Run(host dom.AnyElement, main Component) error {
	_, err := mount(dom.ElementOf(host), main, Route{})
	return err
}

func mount(host Host, v Component, r Route) (*Context, error) {
	c := &Context{Host: host, Route: r}
	var err error
	// The component may be created by an effect, that must not depend on what
	// it reads.
	signal.Untrack(func() { err = v.Mount(c) })
	if err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *Context) close() {
	if c != nil && !c.closed {
		c.closed = true
		c.Scope.Close()
	}
}

// Alive reports whether the component is still mounted. To be checked by a
// goroutine after having waited.
func (c *Context) Alive() bool { return !c.closed }

// Defer calls f when the component leaves.
func (c *Context) Defer(f func()) { c.Scope.Defer(f) }

// Effect is signal.Effect, stopped when the component leaves.
func (c *Context) Effect(f func()) { c.Scope.Defer(signal.Effect(f).Stop) }

// Templates are kept: there is one for each component of the program.
var templates = map[string]core.Template{}

func template(html string) (core.Template, error) {
	t, ok := templates[html]
	if ok {
		return t, nil
	}
	t, err := core.NewTemplate(html)
	if err == nil {
		templates[html] = t
	}
	return t, err
}

// Render adds html to the host, and links views to it. html must have one root
// element, and be a constant: to show a data, use a Signal.
func (c *Context) Render(html string, views ...bind.Binder) error {
	t, err := template(html)
	if err != nil {
		return err
	}
	var b core.Batch
	root := dom.Wrap[dom.Element](b.Clone(t))
	if err := b.Flush(); err != nil {
		return err
	}
	c.Defer(func() {
		root.Remove()
		root.Release()
	})
	// In a fragment, a selector can also designate the root.
	f, err := dom.Doc().CreateDocumentFragment()
	if err != nil {
		return err
	}
	defer f.Release()
	if err := f.AppendChild(root); err != nil {
		return err
	}
	for _, v := range views {
		if err := v.Bind(&c.Scope, f); err != nil {
			return err
		}
	}
	return c.Host.AppendChild(f)
}

// Mount adds a child in an element. The function returned removes it; it is
// called at the latest when the component leaves.
func (c *Context) Mount(host dom.AnyElement, child Component) (unmount func(), err error) {
	k, err := mount(dom.ElementOf(host), child, c.Route)
	if err != nil {
		return func() {}, err
	}
	c.Defer(k.close)
	return k.close, nil
}

// Show displays in host the component returned by f, or nothing if it is nil.
// f is called again, and the component replaced, when a Signal it reads
// changes: to only depend on a condition, read it from a Memo.
func (c *Context) Show(host dom.AnyElement, f func() Component) {
	h := dom.ElementOf(host)
	var shown *Context
	c.Defer(func() { shown.close() })
	c.Effect(func() {
		v := f()
		shown.close()
		shown = nil
		if v == nil {
			return
		}
		k, err := mount(h, v, c.Route)
		if err != nil {
			OnError(err)
			return
		}
		shown = k
	})
}
