//go:build js && wasm

package module_test

import (
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/fetch"
	"github.com/realPy/hogosuru/v2/module"
)

var nCount = core.N("modules")

// The module is the program of the tests itself.
func TestMain(m *testing.M) {
	if n, err := core.Global.GetInt(nCount); err == nil {
		core.Global.Set(nCount, core.Int(n+1))
		select {}
	}
	os.Exit(m.Run())
}

func TestLoad(t *testing.T) {
	if err := core.Global.Set(nCount, core.Int(0)); err != nil {
		t.Fatal(err)
	}
	wasm, err := fetch.Bytes("prog.wasm")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	z.Write(wasm)
	z.Close()
	for i, f := range []func() error{
		func() error { return module.Load("prog.wasm") },
		func() error { return module.Run(wasm) },
		func() error { return module.Run(b.Bytes()) },
	} {
		if err := f(); err != nil {
			t.Fatal(i, err)
		}
		if n, _ := core.Global.GetInt(nCount); n != i+1 {
			t.Fatalf("%d modules started, want %d", n, i+1)
		}
	}
	if err := module.Load("testdata/nope"); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatal(err)
	}
}
