//go:build js && wasm

package main

import (
	"bytes"
	"io"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/fetch"
	"github.com/realPy/hogosuru/v2/stream"
)

// These tests run in a browser, through hogorun, which serves
// hogosuru-brotli.wasm. They give "wasm" as option brotli: the decoder is
// tested even if the browser could decompress brotli itself.

var (
	nStarted  = core.N("brotliStarted")
	nHogosuru = core.N("hogosuru")
	nStart    = core.N("start")
	nUnbrotli = core.N("unbrotli")
	nBrotli   = core.N("brotli")
	nExited   = core.N("exited")
)

// The program started by the tests is the program of the tests itself.
func TestMain(m *testing.M) {
	if n, err := core.Global.GetInt(nStarted); err == nil {
		core.Global.Set(nStarted, core.Int(n+1))
		select {}
	}
	os.Exit(m.Run())
}

func options(brotli core.Arg) core.Arg {
	var o core.Fields
	o.Add(nBrotli, brotli)
	return o.Arg()
}

// start calls start of hogosuru.js, and waits until the program runs.
func start(src core.Arg, opts core.Arg) error {
	h, err := core.Global.GetOwned(nHogosuru)
	if err != nil {
		return err
	}
	p, err := h.CallRef(nStart, src, opts)
	if err != nil {
		return err
	}
	defer p.Release()
	v, err := p.Await()
	v.Release()
	return err
}

func TestStart(t *testing.T) {
	core.Global.Set(nStarted, core.Int(0))
	wasm, err := fetch.Bytes("prog.wasm")
	if err != nil {
		t.Fatal(err)
	}
	z := compress(t, wasm, 5, 22)
	t.Logf("%d bytes, %d with brotli", len(wasm), len(z))
	for i, c := range []struct {
		name string
		src  []byte
		opt  core.Arg
	}{
		{"wasm", z, core.String("wasm")},
		{"browser or wasm", z, core.Bool(true)},
		{"not compressed", wasm, core.Bool(true)},
	} {
		if err := start(core.Bytes(c.src), options(c.opt)); err != nil {
			t.Fatal(c.name, err)
		}
		if n, _ := core.Global.GetInt(nStarted); n != i+1 {
			t.Fatalf("%s: %d programs started, want %d", c.name, n, i+1)
		}
	}
}

func TestStartErrors(t *testing.T) {
	z := compress(t, sample(300000, 9), 9, 22)
	bad := append([]byte(nil), z...)
	for i := 50; i < len(bad); i += 61 {
		bad[i] ^= 0xFF
	}
	for _, c := range []struct {
		name string
		src  []byte
		want string
	}{
		{"truncated", z[:len(z)/2], "cannot decompress the program: the data ends before the end of the stream: it is truncated"},
		{"corrupt", bad, "cannot decompress the program: the data is not valid brotli"},
		{"trailing", append(z, 1, 2, 3), "cannot decompress the program: the data goes on after the end of the stream"},
	} {
		err := start(core.Bytes(c.src), options(core.String("wasm")))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// pieces reads b in pieces of random sizes.
type pieces struct {
	b []byte
	r *rand.Rand
}

func (p *pieces) Read(b []byte) (int, error) {
	if len(p.b) == 0 {
		return 0, io.EOF
	}
	sizes := []int{1, 2, 7, 100, 1000, 4096, 65535, 65536, 65537, 200000}
	n := min(sizes[p.r.IntN(len(sizes))], len(b), len(p.b))
	copy(b, p.b[:n])
	p.b = p.b[n:]
	return n, nil
}

// unbrotli calls unbrotli of hogosuru.js on z, given in pieces.
func unbrotli(t *testing.T, z []byte, seed uint64) ([]byte, error) {
	in, err := stream.FromReader(&pieces{z, rand.New(rand.NewPCG(seed, 3))})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Release()
	h, err := core.Global.GetOwned(nHogosuru)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.CallRef(nUnbrotli, in.Ref.Arg(), options(core.String("wasm")))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	s, err := p.Await()
	if err != nil {
		return nil, err
	}
	r, err := stream.NewReader(dom.Wrap[dom.ReadableStream](s))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	return io.ReadAll(r)
}

func TestUnbrotli(t *testing.T) {
	data := sample(7<<20, 10)
	z := compress(t, data, 6, 24)
	for seed := range uint64(3) {
		got, err := unbrotli(t, z, seed)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("seed %d: %d bytes, want %d, different", seed, len(got), len(data))
		}
	}
	if _, err := unbrotli(t, z[:len(z)-10], 4); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Errorf("truncated: %v", err)
	}
	if got, err := unbrotli(t, []byte("\x00asm\x01\x00\x00\x00"), 5); err != nil || string(got) != "\x00asm\x01\x00\x00\x00" {
		t.Errorf("not compressed: %q %v", got, err)
	}
	if core.LiveRefs() > 20 {
		t.Errorf("%d refs live", core.LiveRefs())
	}
}
