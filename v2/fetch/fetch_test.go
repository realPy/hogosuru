//go:build js && wasm

package fetch_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/fetch"
)

func TestFetch(t *testing.T) {
	refs := core.LiveRefs()
	if s, err := fetch.Text("testdata/hello.txt"); err != nil || s != "héllo" {
		t.Fatalf("%q, %v", s, err)
	}
	if b, err := fetch.Bytes("testdata/hello.txt"); err != nil || string(b) != "héllo" {
		t.Fatalf("%q, %v", b, err)
	}
	if _, err := fetch.Text("testdata/nope"); err == nil || !strings.HasSuffix(err.Error(), "HTTP 404") {
		t.Fatal(err)
	}
	if _, err := fetch.Do("http://127.0.0.1:1/", fetch.Request{}); err == nil {
		t.Fatal("expected an error")
	}
	r, err := fetch.Do("testdata/data.json", fetch.Request{Method: "HEAD", Headers: map[string]string{"X-Test": "1"}})
	if err != nil || !r.OK || r.Header("content-type") != "application/json" || r.Header("nope") != "" {
		t.Fatalf("%+v, %v", r, err)
	}
	r.Close()
	if r, err = fetch.Do("testdata/data.json", fetch.Request{}); err != nil {
		t.Fatal(err)
	}
	v, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	x, err := v.GetOwned(core.N("x"))
	if n, _ := x.GetInt(core.N("length")); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	v.Release()
	r.Close()
	if r, err = fetch.Do("testdata/hello.txt", fetch.Request{Method: "POST", Body: core.String("data")}); err != nil || r.OK {
		t.Fatal(r, err) // refused by the server
	}
	r.Close()
	_, err = fetch.Do("/slow", fetch.Request{Timeout: 50})
	var e *core.Error
	if !errors.As(err, &e) || e.Name != "TimeoutError" {
		t.Fatal(err)
	}
	if r, err = fetch.Do("testdata/hello.txt", fetch.Request{Timeout: 5000}); err != nil {
		t.Fatal(err)
	}
	r.Close()
	if n := core.LiveRefs(); n > refs+1 { // AbortSignal, kept
		t.Errorf("refs: %d -> %d", refs, n)
	}
}
