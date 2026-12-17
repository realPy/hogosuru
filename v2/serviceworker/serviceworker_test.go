//go:build js && wasm

package serviceworker_test

import (
	"os"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/fetch"
	"github.com/realPy/hogosuru/v2/serviceworker"
)

// The service worker is the program of the tests itself.
func TestMain(m *testing.M) {
	if serviceworker.Inside() {
		cacheFirst := serviceworker.CacheFirst("v1")
		serviceworker.Serve(serviceworker.Handlers{
			Install: func(dom.ExtendableEvent) error {
				if err := serviceworker.Precache("v1", "testdata/cached.txt"); err != nil {
					return err
				}
				return serviceworker.SkipWaiting()
			},
			Activate: func(dom.ExtendableEvent) error {
				if err := serviceworker.KeepCaches("v1"); err != nil {
					return err
				}
				return serviceworker.Claim()
			},
			Fetch: func(e dom.FetchEvent) (dom.Response, error) {
				url := e.Request().URL()
				switch {
				case strings.HasSuffix(url, "/virtual"):
					return dom.NewResponseWith(core.String("made by Go"), dom.ResponseInit{Status: dom.Ptr(201)})
				case strings.Contains(url, "/testdata/"):
					return cacheFirst(e)
				}
				return dom.Response{}, nil
			},
		})
	}
	os.Exit(m.Run())
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestServiceWorker(t *testing.T) {
	old := must[dom.Cache](t)(must[dom.Promise[dom.Cache]](t)(must[dom.CacheStorage](t)(cacheStorage()).Open("v0")).Await())
	old.Release()

	container := dom.Win().Navigator().ServiceWorker()
	changed := make(chan struct{}, 1)
	defer container.OnControllerChange(func(dom.Event) { changed <- struct{}{} }).Stop()
	reg := must[dom.ServiceWorkerRegistration](t)(must[dom.Promise[dom.ServiceWorkerRegistration]](t)(container.Register("hogosuru-sw.js?wasm=prog.wasm&v=1")).Await())
	defer reg.Release()
	<-changed // Claim

	r := must[*fetch.Response](t)(fetch.Do("virtual", fetch.Request{}))
	defer r.Close()
	if text := must[string](t)(r.Text()); r.Status != 201 || text != "made by Go" {
		t.Fatal(r.Status, text)
	}
	if s := must[string](t)(fetch.Text("testdata/cached.txt")); s != "cached" {
		t.Fatalf("%q", s)
	}
	// What was downloaded is kept too.
	if s := must[string](t)(fetch.Text("testdata/other.txt")); s != "other" {
		t.Fatalf("%q", s)
	}
	c := must[dom.CacheStorage](t)(cacheStorage())
	names := strings.Join(must[[]string](t)(must[dom.Promise[[]string]](t)(c.Keys()).Await()), ",")
	if names != "v1,hogosuru-program" && names != "hogosuru-program,v1" {
		t.Errorf("caches: %s", names)
	}
	v1 := must[dom.Cache](t)(must[dom.Promise[dom.Cache]](t)(c.Open("v1")).Await())
	defer v1.Release()
	keys := must[[]dom.Request](t)(must[dom.Promise[[]dom.Request]](t)(v1.Keys()).Await())
	if len(keys) != 2 {
		t.Errorf("%d files in the cache", len(keys))
	}
	for _, k := range keys {
		k.Release()
	}
	if !must[bool](t)(must[dom.Promise[bool]](t)(reg.Unregister()).Await()) {
		t.Error("unregister")
	}
}

func cacheStorage() (dom.CacheStorage, error) {
	r, err := core.Global.GetOwned(core.N("caches"))
	return dom.Wrap[dom.CacheStorage](r), err
}
