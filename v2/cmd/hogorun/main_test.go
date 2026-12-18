package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// get returns the status, the type and the body of an address of the handler.
func get(t *testing.T, h http.Handler, method, path string) (int, string, string) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	b, _ := io.ReadAll(w.Result().Body)
	return w.Code, w.Header().Get("Content-Type"), string(b)
}

func newTestHandler(t *testing.T, c config) http.Handler {
	t.Helper()
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog")
	files := map[string]string{
		prog:                                         "\x00asm",
		filepath.Join(dir, "site", "index.html"):     "<p>app</p>",
		filepath.Join(dir, "site", "main.html"):      "<p>main</p>",
		filepath.Join(dir, "site", "api", "v1", "x"): `{"a":1}`,
		filepath.Join(dir, "secret"):                 "secret",
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if c.static != "" {
		c.static = filepath.Join(dir, c.static)
	}
	h, err := newHandler(prog, []string{prog}, c, []byte("// wasm_exec"), make(chan int, 1))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestWithoutStatic(t *testing.T) {
	h := newTestHandler(t, config{})
	if code, _, body := get(t, h, "GET", "/"); code != 200 || !strings.Contains(body, "main.js") {
		t.Errorf("page: %d %q", code, body)
	}
	if code, _, _ := get(t, h, "GET", "/main.html"); code != 404 {
		t.Errorf("no static folder: %d, want 404", code)
	}
	if code, _, _ := get(t, h, "GET", "/app.wasm"); code != 404 {
		t.Errorf("no -as: %d, want 404", code)
	}
}

func TestStatic(t *testing.T) {
	h := newTestHandler(t, config{static: "site"})
	for path, want := range map[string]string{
		"/main.html":    "<p>main</p>",
		"/api/v1/x":     `{"a":1}`,
		"/wasm_exec.js": "// wasm_exec", // the addresses of hogorun come first
		"/prog.wasm":    "\x00asm",
	} {
		if code, _, body := get(t, h, "GET", path); code != 200 || body != want {
			t.Errorf("%s: %d %q, want %q", path, code, body, want)
		}
	}
	// the page of hogorun stays at /
	if _, _, body := get(t, h, "GET", "/"); !strings.Contains(body, "main.js") {
		t.Errorf("/: %q", body)
	}
	// any method, as the file
	if code, _, body := get(t, h, "PUT", "/api/v1/x"); code != 200 || body != `{"a":1}` {
		t.Errorf("PUT: %d %q", code, body)
	}
	if code, _, _ := get(t, h, "GET", "/nothing"); code != 404 {
		t.Errorf("missing file: %d", code)
	}
	if _, _, body := get(t, h, "GET", "/../secret"); body == "secret" {
		t.Error("a file out of the folder is served")
	}
}

func TestIndex(t *testing.T) {
	h := newTestHandler(t, config{static: "site", index: "index.html", as: "app.wasm"})
	code, mime, body := get(t, h, "GET", "/")
	if code != 200 || body != "<p>app</p>" || !strings.HasPrefix(mime, "text/html") {
		t.Errorf("/: %d %q %q", code, mime, body)
	}
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if p := w.Header().Get("Content-Security-Policy"); p != "" {
		t.Errorf("the page of the application has a policy: %q", p)
	}
	if code, mime, body := get(t, h, "GET", "/app.wasm"); code != 200 || body != "\x00asm" || mime != "application/wasm" {
		t.Errorf("/app.wasm: %d %q %q", code, mime, body)
	}
	if _, _, body := get(t, h, "GET", "/hogosuru.js"); body == "" {
		t.Error("/hogosuru.js is empty")
	}
	if code, mime, body := get(t, h, "GET", "/hogosuru-brotli.wasm"); code != 200 || mime != "application/wasm" || !strings.HasPrefix(body, "\x00asm") {
		t.Errorf("/hogosuru-brotli.wasm: %d %q", code, mime)
	}
}

func TestIndexNeedsStatic(t *testing.T) {
	if _, err := newHandler("prog", nil, config{index: "index.html"}, nil, nil); err == nil {
		t.Error("-index without -static is accepted")
	}
}
