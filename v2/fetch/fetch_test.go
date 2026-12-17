//go:build js && wasm

package fetch_test

import (
	"bytes"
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

func TestUpload(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<20) // 16 MB
	refs := 0
	for range 2 { // the second time, the constructors are kept
		refs = core.LiveRefs()
		calls, partial, last, size := 0, 0, int64(0), int64(0)
		r, err := fetch.Upload("/upload", fetch.Request{
			Body: core.Bytes(data), Headers: map[string]string{"X-Test": "yes-", "Content-Type": "image/x"},
		}, func(sent, total int64) {
			calls++
			if sent < last {
				t.Errorf("%d after %d", sent, last)
			}
			if sent > 0 && sent < total {
				partial++
			}
			last, size = sent, total
		})
		if err != nil {
			t.Fatal(err)
		}
		if partial < 2 || last != int64(len(data)) || size != last {
			t.Errorf("%d calls, %d before the end, %d / %d", calls, partial, last, size)
		}
		text, err := r.Text()
		if err != nil || text != "16777216 bytes é" || r.Status != 201 || !r.OK || r.Header("X-Got") != "yes-image/x" || !strings.HasSuffix(r.URL, "/upload") {
			t.Errorf("%q %v %+v %q", text, err, r, r.Header("X-Got"))
		}
		r.Close()
	}

	// The statuses that are not an error, without progress.
	r, err := fetch.Upload("testdata/nope", fetch.Request{Method: "GET"}, nil)
	if err != nil || r.Status != 404 || r.OK {
		t.Fatal(r, err)
	}
	r.Close()

	name := func(err error) string {
		var e *core.Error
		if !errors.As(err, &e) {
			return ""
		}
		return e.Name
	}
	if _, err := fetch.Upload("/slow", fetch.Request{Method: "GET", Timeout: 30}, nil); name(err) != "TimeoutError" {
		t.Error(err)
	}
	if _, err := fetch.Upload("http://127.0.0.1:1/", fetch.Request{}, nil); err == nil || !strings.Contains(err.Error(), "network error") {
		t.Error(err)
	}
	if _, err := fetch.Upload("/upload", fetch.Request{Method: "b a d"}, nil); name(err) != "SyntaxError" {
		t.Error(err)
	}

	ctor, err := core.Global.Get(core.N("AbortController"))
	if err != nil {
		t.Fatal(err)
	}
	defer ctor.Release()
	c, err := ctor.New()
	if err != nil {
		t.Fatal(err)
	}
	signal, _ := c.GetOwned(core.N("signal"))
	stopped := false
	for range 2 { // cancelled while sending, then before
		_, err = fetch.Upload("/upload", fetch.Request{Body: core.Bytes(data), Signal: signal}, func(sent, total int64) {
			if !stopped {
				stopped = true
				c.Call(core.N("abort"))
			}
		})
		if name(err) != "AbortError" {
			t.Error(err)
		}
	}
	c.Release()
	ctor.Release()
	if n := core.LiveRefs(); n > refs {
		t.Errorf("refs: %d -> %d", refs, n)
	}
}
