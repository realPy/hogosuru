//go:build js && wasm

package serviceworker

import (
	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
)

var (
	nClass      = core.N("ServiceWorkerGlobalScope")
	nServe      = core.N("hogosuruServe")
	nCaches     = core.N("caches")
	nClients    = core.N("clients")
	nClaim      = core.N("claim")
	nSkip       = core.N("skipWaiting")
	nFetch      = core.N("fetch")
	nRegistered = core.N("registration")
)

// Handlers are the functions called for the events. They run in goroutines, and
// may wait. The event is valid until they return. All are optional.
type Handlers struct {
	Install  func(dom.ExtendableEvent) error
	Activate func(dom.ExtendableEvent) error
	// Fetch answers a request of a page. With a null Response or an error, the
	// network answers. The Response is then released.
	Fetch             func(dom.FetchEvent) (dom.Response, error)
	Push              func(dom.PushEvent) error
	NotificationClick func(dom.NotificationEvent) error
	Message           func(dom.ExtendableMessageEvent) error
}

// Inside reports whether the program runs in a service worker.
func Inside() bool {
	ok, err := core.Global.IsA(nClass)
	return err == nil && ok
}

// Serve handles the events. It never returns.
func Serve(h Handlers) {
	f := core.NewCallback(func(args []core.Ref) core.Arg {
		kind, _ := args[0].Text()
		event, err := args[1].Dup()
		if err != nil {
			return core.Arg{}
		}
		p, err := core.NewPromise(func(s *core.Scope) (core.Arg, error) {
			s.Own(event)
			return h.handle(s, kind, event)
		})
		if err != nil {
			event.Release()
			return core.Arg{}
		}
		go p.Release() // once returned
		return p.Arg()
	})
	if err := core.Global.Call(nServe, f.Ref.Arg()); err != nil {
		println("serviceworker:", err.Error())
	}
	select {}
}

func (h *Handlers) handle(s *core.Scope, kind string, e core.Ref) (core.Arg, error) {
	var err error
	switch {
	case kind == "install" && h.Install != nil:
		err = h.Install(dom.Wrap[dom.ExtendableEvent](e))
	case kind == "activate" && h.Activate != nil:
		err = h.Activate(dom.Wrap[dom.ExtendableEvent](e))
	case kind == "push" && h.Push != nil:
		err = h.Push(dom.Wrap[dom.PushEvent](e))
	case kind == "notificationclick" && h.NotificationClick != nil:
		err = h.NotificationClick(dom.Wrap[dom.NotificationEvent](e))
	case kind == "message" && h.Message != nil:
		err = h.Message(dom.Wrap[dom.ExtendableMessageEvent](e))
	case kind == "fetch" && h.Fetch != nil:
		var r dom.Response
		if r, err = h.Fetch(dom.Wrap[dom.FetchEvent](e)); err == nil && !r.IsNull() {
			return s.Own(r.Ref).Arg(), nil
		}
	}
	return core.Arg{}, err
}

func caches() (dom.CacheStorage, error) {
	r, err := core.Global.GetOwned(nCaches)
	return dom.Wrap[dom.CacheStorage](r), err
}

func open(name string) (dom.Cache, error) {
	c, err := caches()
	if err != nil {
		return dom.Cache{}, err
	}
	p, err := c.Open(name)
	if err != nil {
		return dom.Cache{}, err
	}
	return p.Await()
}

// Precache downloads files in a cache. It fails if one of them is missing.
func Precache(cache string, urls ...string) error {
	c, err := open(cache)
	if err != nil {
		return err
	}
	defer c.Release()
	list := make([]core.Arg, len(urls))
	for i, u := range urls {
		list[i] = core.String(u)
	}
	p, err := c.AddAll(list)
	if err != nil {
		return err
	}
	_, err = p.Await()
	return err
}

// program is the cache of hogosuru-sw.js.
const program = "hogosuru-program"

// KeepCaches deletes the caches of the site having another name.
func KeepCaches(names ...string) error {
	c, err := caches()
	if err != nil {
		return err
	}
	p, err := c.Keys()
	if err != nil {
		return err
	}
	all, err := p.Await()
	if err != nil {
		return err
	}
next:
	for _, name := range all {
		for _, keep := range append(names, program) {
			if name == keep {
				continue next
			}
		}
		p, err := c.Delete(name)
		if err == nil {
			_, err = p.Await()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func await(p core.Ref, err error) (core.Ref, error) {
	if err != nil {
		return core.Null, err
	}
	defer p.Release()
	return p.Await()
}

func cached(c dom.Cache, e dom.FetchEvent) (dom.Response, error) {
	p, err := c.Match(e.Request().Arg())
	if err != nil {
		return dom.Response{}, err
	}
	return p.Await()
}

// download asks the network, and keeps a copy of a good answer.
func download(c dom.Cache, e dom.FetchEvent) (dom.Response, error) {
	r, err := await(core.Global.CallRef(nFetch, e.Request().Arg()))
	if err != nil {
		return dom.Response{}, err
	}
	resp := dom.Wrap[dom.Response](r)
	if resp.Ok() {
		clone, err := resp.Clone()
		if err == nil {
			p, err := c.Put(e.Request().Arg(), clone)
			if err == nil {
				p.Await() // a full disk must not prevent from answering
			}
			clone.Release()
		}
	}
	return resp, nil
}

func strategy(cache string, f func(dom.Cache, dom.FetchEvent) (dom.Response, error)) func(dom.FetchEvent) (dom.Response, error) {
	return func(e dom.FetchEvent) (dom.Response, error) {
		if e.Request().Method() != "GET" {
			return dom.Response{}, nil
		}
		c, err := open(cache)
		if err != nil {
			return dom.Response{}, err
		}
		defer c.Release()
		return f(c, e)
	}
}

// CacheFirst answers from a cache, and fills it with what is missing: for files
// whose address changes with their content.
func CacheFirst(cache string) func(dom.FetchEvent) (dom.Response, error) {
	return strategy(cache, func(c dom.Cache, e dom.FetchEvent) (dom.Response, error) {
		if r, err := cached(c, e); err != nil || !r.IsNull() {
			return r, err
		}
		return download(c, e)
	})
}

// NetworkFirst answers from the network, and from a cache when offline.
func NetworkFirst(cache string) func(dom.FetchEvent) (dom.Response, error) {
	return strategy(cache, func(c dom.Cache, e dom.FetchEvent) (dom.Response, error) {
		r, err := download(c, e)
		if err == nil {
			return r, nil
		}
		if r, e := cached(c, e); e == nil && !r.IsNull() {
			return r, nil
		}
		return r, err
	})
}

// SkipWaiting replaces at once the previous version of the program, instead of
// waiting for its pages to be closed. To be called by Install.
func SkipWaiting() error {
	r, err := await(core.Global.CallRef(nSkip))
	r.Release()
	return err
}

// Claim handles the pages already open. To be called by Activate.
func Claim() error {
	c, err := core.Global.GetOwned(nClients)
	if err != nil {
		return err
	}
	r, err := await(c.CallRef(nClaim))
	r.Release()
	return err
}

// Registration gives access to ShowNotification.
func Registration() (dom.ServiceWorkerRegistration, error) {
	r, err := core.Global.GetOwned(nRegistered)
	return dom.Wrap[dom.ServiceWorkerRegistration](r), err
}
