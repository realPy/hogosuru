//go:build js && wasm

package ui

import (
	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
)

// Element is a custom element present in the page.
type Element struct {
	attrs map[string]*signal.Signal[string]
	host  dom.Element
	c     *Context
}

// Attr returns the value of one of the attributes given to Define, which follows
// its changes. It is empty if the attribute is missing.
func (e *Element) Attr(name string) *signal.Signal[string] {
	s := e.attrs[name]
	if s == nil {
		panic("ui: attribute " + name + " not given to Define")
	}
	return s
}

var (
	nElement = core.N("$hogosuru")
	elements = map[int]*Element{}
	lastID   int
)

// Define makes a component usable in any HTML, also outside of this program:
//
//	ui.Define("my-counter", []string{"start"}, func(e *ui.Element) ui.Component {
//		return &Counter{Start: e.Attr("start")}
//	})
//
// is shown by <my-counter start="3"></my-counter>. The name must contain a dash.
// The component is mounted each time the element enters a page. An element
// cannot be undefined.
func Define(name string, attrs []string, f func(e *Element) Component) error {
	return core.DefineElement(name, attrs, func(event string, r, attr, value core.Ref) {
		id, _ := r.GetInt(nElement)
		e := elements[id]
		switch event {
		case "connected":
			connect(r, attrs, f)
		case "attribute":
			if e != nil {
				name, _ := attr.Text()
				v, _ := value.Text()
				e.attrs[name].Set(v)
			}
		case "disconnected":
			if e != nil {
				delete(elements, id)
				r.Set(nElement, core.Int(0))
				e.c.close()
				e.host.Release()
			}
		}
	})
}

func connect(r core.Ref, attrs []string, f func(e *Element) Component) {
	host, err := r.Dup()
	if err != nil {
		OnError(err)
		return
	}
	e := &Element{attrs: map[string]*signal.Signal[string]{}, host: dom.Wrap[dom.Element](host)}
	for _, a := range attrs {
		v, _, _ := e.host.GetAttribute(a)
		e.attrs[a] = signal.New(v)
	}
	lastID++
	elements[lastID] = e
	r.Set(nElement, core.Int(lastID))
	if e.c, err = mount(e.host, f(e), Route{}); err != nil {
		OnError(err)
	}
}
