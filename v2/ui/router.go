//go:build js && wasm

package ui

import (
	"errors"
	"strings"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
)

// Mode tells where the route is in the address.
type Mode int

const (
	// Hash uses the fragment, as in /index.html#/user/3. It works with any
	// server.
	Hash Mode = iota
	// Path uses the path, as in /user/3. The server must answer with the
	// application for all the routes. The links to them do not reload the page.
	Path
)

// Router shows the component of the current address.
//
//	r := ui.NewRouter(ui.Hash)
//	r.Layout = &Frame{}
//	r.Handle("/", func(ui.Route) ui.Component { return &Home{} })
//	r.Handle("/user/{id}", func(r ui.Route) ui.Component { return &User{ID: r.Param("id")} })
//	r.Handle("/files/{path...}", ...)
//	err := r.Start(dom.Doc().Body())
//
// If several routes match, the most specific one is taken, whatever their order.
type Router struct {
	// Layout surrounds the pages, if set. It stays when the page changes.
	Layout Layout
	// NotFound is shown for an unknown route, if set.
	NotFound func(Route) Component
	// Base is the prefix of the routes with Path, such as "/app".
	Base string
	// Current is the path shown, with its query.
	Current *signal.Signal[string]

	mode     Mode
	patterns []pattern
	scope    core.Scope
	layout   *Context
	host     Host
	page     *Context
	wanted   string // page being loaded or shown
	requests int
}

// NewRouter returns a Router.
func NewRouter(mode Mode) *Router {
	return &Router{mode: mode, Current: signal.New("")}
}

// Handle adds a route. It panics if it is malformed or already present.
func (r *Router) Handle(route string, page func(Route) Component) {
	p := parsePattern(route)
	for _, q := range r.patterns {
		if p.same(q) {
			panic("ui: route " + route + " already present")
		}
	}
	p.build = page
	r.patterns = append(r.patterns, p)
}

// Start shows the page of the current address, and follows its changes.
func (r *Router) Start(host dom.AnyElement) error {
	r.host = dom.ElementOf(host)
	if r.Layout != nil {
		c, err := mount(r.host, r.Layout, Route{})
		if err != nil {
			return err
		}
		r.layout, r.host = c, r.Layout.Outlet()
		if r.host.IsNull() {
			return errors.New("ui: the layout has no outlet")
		}
	}
	// Also fired when the fragment changes.
	r.scope.Defer(dom.Win().OnPopState(func(dom.PopStateEvent) { r.navigate(r.address()) }).Stop)
	if r.mode == Path {
		r.scope.Defer(dom.Doc().OnClick(r.click).Stop)
	}
	r.navigate(r.address())
	return nil
}

// Stop removes the page and the layout.
func (r *Router) Stop() {
	r.requests++
	r.scope.Close()
	r.page.close()
	r.layout.close()
	r.page, r.layout, r.wanted = nil, nil, ""
}

// address returns the route in the address bar.
func (r *Router) address() string {
	l := dom.Win().Location()
	if r.mode == Hash {
		return clean(strings.TrimPrefix(l.Hash(), "#"))
	}
	path, _ := r.inBase(l.Pathname())
	return clean(path + l.Search())
}

func (r *Router) inBase(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, r.Base)
	return rest, ok && (rest == "" || rest[0] == '/')
}

func clean(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}

// URL returns the address of a route, for a link.
func (r *Router) URL(route string) string {
	if r.mode == Hash {
		return "#" + clean(route)
	}
	return r.Base + clean(route)
}

// Go shows a route, and adds it to the history.
func (r *Router) Go(route string) error {
	if clean(route) == r.wanted {
		return nil
	}
	if err := dom.Win().History().PushState(core.Null.Arg(), "", r.URL(route)); err != nil {
		return err
	}
	r.navigate(clean(route))
	return dom.Win().ScrollToXY(0, 0)
}

// Replace is Go, without keeping the current page in the history.
func (r *Router) Replace(route string) error {
	if err := dom.Win().History().ReplaceState(core.Null.Arg(), "", r.URL(route)); err != nil {
		return err
	}
	r.navigate(clean(route))
	return nil
}

func (r *Router) navigate(path string) {
	if path == r.wanted {
		return
	}
	r.wanted = path
	r.requests++
	request := r.requests
	p, route := find(r.patterns, path)
	var v Component
	switch {
	case p != nil:
		v = p.build(route)
	case r.NotFound != nil:
		v = r.NotFound(route)
	default:
		OnError(errors.New("ui: no route for " + path))
	}
	l, ok := v.(Loader)
	if !ok {
		r.show(v, route, path)
		return
	}
	go func() {
		err := l.Load(route)
		if request != r.requests {
			return // the user is already elsewhere
		}
		if err != nil {
			r.wanted = "" // another try is possible
			OnError(err)
			return
		}
		r.show(v, route, path)
	}()
}

func (r *Router) show(v Component, route Route, path string) {
	r.page.close()
	r.page = nil
	if v != nil {
		c, err := mount(r.host, v, route)
		if err != nil {
			OnError(err)
		}
		r.page = c
	}
	r.Current.Set(path)
}

// click follows the links to the application without reloading it.
func (r *Router) click(e dom.PointerEvent) {
	if e.DefaultPrevented() || e.Button() != 0 || e.CtrlKey() || e.MetaKey() || e.ShiftKey() || e.AltKey() {
		return
	}
	target, ok := dom.As[dom.Element](e.Target())
	if !ok {
		return
	}
	link, err := target.Closest("a[href]")
	if err != nil || link.IsNull() {
		return
	}
	defer link.Release()
	a, ok := dom.As[dom.HTMLAnchorElement](link)
	if !ok || a.Target() != "" && a.Target() != "_self" {
		return
	}
	if download, _ := a.HasAttribute("download"); download {
		return
	}
	l := dom.Win().Location()
	path, ok := r.inBase(a.Pathname())
	if !ok || a.Origin() != l.Origin() || a.Hash() != "" && a.Pathname() == l.Pathname() && a.Search() == l.Search() {
		return
	}
	e.PreventDefault()
	if err := r.Go(path + a.Search()); err != nil {
		OnError(err)
	}
}
