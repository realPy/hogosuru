//go:build js && wasm

package stream_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/stream"
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

type closer struct {
	io.Reader
	closed *int
}

func (c closer) Close() error { *c.closed++; return nil }

func TestRoundTrip(t *testing.T) {
	data := bytes.Repeat([]byte("héllo, "), 40000)
	refs := 0
	for i := range 2 { // the second time, the constructors exist
		refs = core.LiveRefs()
		closed := 0
		s := must[dom.ReadableStream](t)(stream.FromReader(closer{bytes.NewReader(data), &closed}))
		z := must[dom.ReadableStream](t)(stream.Compress(s, dom.CompressionFormatGzip))
		r := must[io.ReadCloser](t)(stream.NewReader(z))
		packed := must[[]byte](t)(io.ReadAll(r))
		r.Close()
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if closed != 1 || len(packed) >= len(data)/10 {
			t.Fatal(closed, len(packed))
		}
		std := must[*gzip.Reader](t)(gzip.NewReader(bytes.NewReader(packed)))
		if got := must[[]byte](t)(io.ReadAll(std)); !bytes.Equal(got, data) {
			t.Fatal("not what Go reads")
		}
		s = must[dom.ReadableStream](t)(stream.FromReader(bytes.NewReader(packed)))
		r = must[io.ReadCloser](t)(stream.NewReader(must[dom.ReadableStream](t)(stream.Decompress(s, dom.CompressionFormatGzip))))
		if got := must[[]byte](t)(io.ReadAll(r)); !bytes.Equal(got, data) {
			t.Fatal("not the same")
		}
		r.Close()
		if n := core.LiveRefs(); i == 1 && n > refs+2 {
			t.Errorf("refs: %d -> %d", refs, n)
		}
	}
}

func TestErrorsAndCancel(t *testing.T) {
	failing := io.MultiReader(strings.NewReader("start"), failingReader{})
	r := must[io.ReadCloser](t)(stream.NewReader(must[dom.ReadableStream](t)(stream.FromReader(failing))))
	got, err := io.ReadAll(r)
	if string(got) != "start" || err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("%q, %v", got, err)
	}
	r.Close()

	closed := 0
	endless := closer{endlessReader{}, &closed}
	r = must[io.ReadCloser](t)(stream.NewReader(must[dom.ReadableStream](t)(stream.FromReader(endless))))
	if _, err := io.ReadFull(r, make([]byte, 100000)); err != nil {
		t.Fatal(err)
	}
	r.Close()
	if closed != 1 {
		t.Fatal("the source is not closed")
	}
	if _, err := r.Read(make([]byte, 1)); err == nil {
		t.Fatal("expected an error")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("broken") }

type endlessReader struct{}

func (endlessReader) Read(b []byte) (int, error) { return len(b), nil }

func TestWriter(t *testing.T) {
	ts := must[dom.TransformStream](t)(dom.NewTransformStream())
	defer ts.Release()
	dup := func(r core.Ref) core.Ref { return must[core.Ref](t)(r.Dup()) }
	w := must[io.WriteCloser](t)(stream.NewWriter(dom.Wrap[dom.WritableStream](dup(ts.Writable().Ref))))
	r := must[io.ReadCloser](t)(stream.NewReader(dom.Wrap[dom.ReadableStream](dup(ts.Readable().Ref))))
	go func() {
		io.WriteString(w, "one ")
		io.WriteString(w, "two")
		w.Close()
	}()
	if got := must[[]byte](t)(io.ReadAll(r)); string(got) != "one two" {
		t.Fatalf("%q", got)
	}
	r.Close()
}
