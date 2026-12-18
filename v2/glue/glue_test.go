package glue

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// hogosuru-brotli.sum is written by brotli/build.sh with the hashes of the
// decoder it built and of its sources: they must not have changed since.
func TestBrotliBuilt(t *testing.T) {
	f, err := os.Open("hogosuru-brotli.sum")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "tinygo ") {
		t.Fatal("hogosuru-brotli.sum: no TinyGo version")
	}
	var listed []string
	for sc.Scan() {
		hash, name, ok := strings.Cut(sc.Text(), "  ")
		if !ok {
			t.Fatalf("hogosuru-brotli.sum: %q", sc.Text())
		}
		b, err := os.ReadFile(filepath.FromSlash(name))
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != hash {
			t.Errorf("%s changed since hogosuru-brotli.wasm was built: run go generate in glue/brotli", name)
		}
		listed = append(listed, name)
	}
	if !slices.Contains(listed, "hogosuru-brotli.wasm") {
		t.Error("hogosuru-brotli.sum: no hash of hogosuru-brotli.wasm")
	}
	if sum := sha256.Sum256(BrotliWASM); !bytes.Equal(sum[:], hashOf(t, "hogosuru-brotli.wasm")) {
		t.Error("BrotliWASM is not hogosuru-brotli.wasm")
	}
	// Every source is listed: a new file must be built too.
	sources := []string{"brotli/build.sh", "brotli/go.mod", "brotli/go.sum"}
	gos, _ := filepath.Glob("brotli/*.go")
	for _, g := range gos {
		if !strings.HasSuffix(g, "_test.go") {
			sources = append(sources, filepath.ToSlash(g))
		}
	}
	for _, s := range sources {
		if !slices.Contains(listed, s) {
			t.Errorf("%s is not in hogosuru-brotli.sum: run go generate in glue/brotli", s)
		}
	}
}

func hashOf(t *testing.T, name string) []byte {
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return sum[:]
}
