package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// client is a WebSocket client as a browser: its frames are masked.
type client struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(t *testing.T, srv *httptest.Server, path string) *client {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n")
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status %d", resp.StatusCode)
	}
	// the example of RFC 6455
	if got := resp.Header.Get("Sec-WebSocket-Accept"); got != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("accept %q", got)
	}
	return &client{conn: conn, r: r}
}

// write sends a masked frame; fin false for a part of a message.
func (c *client) write(opcode byte, fin bool, data []byte) {
	head := opcode
	if fin {
		head |= 0x80
	}
	b := []byte{head}
	switch n := len(data); {
	case n <= 125:
		b = append(b, 0x80|byte(n))
	case n <= 0xffff:
		b = binary.BigEndian.AppendUint16(append(b, 0x80|126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 0x80|127), uint64(n))
	}
	mask := []byte{1, 2, 3, 4}
	b = append(b, mask...)
	for i, x := range data {
		b = append(b, x^mask[i%4])
	}
	c.conn.Write(b)
}

// read reads a frame of the server (not masked).
func (c *client) read(t *testing.T) (byte, []byte) {
	t.Helper()
	head := make([]byte, 2)
	if _, err := io.ReadFull(c.r, head); err != nil {
		t.Fatal(err)
	}
	if head[1]&0x80 != 0 {
		t.Fatal("a frame of the server is masked")
	}
	size := uint64(head[1])
	switch size {
	case 126:
		b := make([]byte, 2)
		io.ReadFull(c.r, b)
		size = uint64(binary.BigEndian.Uint16(b))
	case 127:
		b := make([]byte, 8)
		io.ReadFull(c.r, b)
		size = binary.BigEndian.Uint64(b)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(c.r, data); err != nil {
		t.Fatal(err)
	}
	return head[0], data
}

// syncBuffer is the log of the hub, written by its goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (s *syncBuffer) wait(t *testing.T, text string) {
	t.Helper()
	for range 200 {
		if strings.Contains(s.String(), text) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%q not in the log:\n%s", text, s.String())
}

func wsServer(t *testing.T, c config) (*httptest.Server, *syncBuffer) {
	t.Helper()
	log := &syncBuffer{}
	c.hub = newHub(log)
	h, err := newHandler("prog", []string{"prog"}, c, []byte("// wasm_exec"), make(chan int, 1))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, log
}

func post(t *testing.T, srv *httptest.Server, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/hogorun-ws", "text/plain", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestWSFromThePage(t *testing.T) {
	srv, log := wsServer(t, config{ws: "/ws"})
	c := dial(t, srv, "/ws")
	log.wait(t, "websocket opened /ws")

	c.write(1, true, []byte(`{"hello":1}`))
	log.wait(t, `websocket < {"hello":1}`)

	// a message in three frames, with a ping between them
	c.write(1, false, []byte("par"))
	c.write(9, true, []byte("p"))
	if op, data := c.read(t); op != 0x8a || string(data) != "p" {
		t.Fatalf("pong %x %q", op, data)
	}
	c.write(0, false, []byte("ts "))
	c.write(0, true, []byte("joined"))
	log.wait(t, "websocket < parts joined")

	// close: answered with its code
	c.write(8, true, []byte{0x03, 0xe8})
	if op, data := c.read(t); op != 0x88 || !bytes.Equal(data, []byte{0x03, 0xe8}) {
		t.Fatalf("close %x %v", op, data)
	}
	log.wait(t, "websocket closed /ws")
}

func TestWSToThePage(t *testing.T) {
	srv, log := wsServer(t, config{ws: "ws"}) // the slash is optional
	if code, body := post(t, srv, "x"); code != http.StatusConflict || !strings.Contains(body, "no websocket") {
		t.Errorf("no connection: %d %q", code, body)
	}

	a, b := dial(t, srv, "/ws"), dial(t, srv, "/ws")
	for strings.Count(log.String(), "opened") < 2 {
		time.Sleep(10 * time.Millisecond)
	}
	for _, msg := range []string{`{"state":"on"}`, strings.Repeat("é", 200), strings.Repeat("x", 70000)} {
		if code, body := post(t, srv, msg); code != 200 || body != "2" {
			t.Fatalf("send: %d %q", code, body)
		}
		for _, c := range []*client{a, b} {
			if op, data := c.read(t); op != 0x81 || string(data) != msg {
				t.Fatalf("received %x %d bytes, want %d", op, len(data), len(msg))
			}
		}
	}

	// a connection closed is no longer counted
	a.conn.Close()
	log.wait(t, "websocket closed /ws")
	if code, body := post(t, srv, "after"); code != 200 || body != "1" {
		t.Errorf("after a close: %d %q", code, body)
	}
}

func TestWSNotAWebSocket(t *testing.T) {
	srv, _ := wsServer(t, config{ws: "/ws"})
	resp, err := http.Get(srv.URL + "/ws")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("plain GET: %d", resp.StatusCode)
	}
}

func TestWSScriptInThePages(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html><HEAD lang=x><title>a</title></head><body></body></html>"), 0o644)
	os.WriteFile(filepath.Join(dir, "bare.html"), []byte("<p>no head</p>"), 0o644)

	for _, c := range []struct {
		conf config
		want string
	}{
		{config{ws: "/ws", static: dir, index: "index.html"}, "<html><HEAD lang=x>" + wsScript + "<title>a</title>"},
		{config{ws: "/ws", static: dir, index: "bare.html"}, wsScript + "<p>no head</p>"},
		{config{ws: "/ws"}, wsScript},
	} {
		srv, _ := wsServer(t, c.conf)
		resp, err := http.Get(srv.URL + "/")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(b), c.want) {
			t.Errorf("%+v: page %q", c.conf, b)
		}
		resp, _ = http.Get(srv.URL + "/hogorun-ws.js")
		js, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(js), "globalThis.hogorunWS") {
			t.Errorf("hogorun-ws.js: %q", js)
		}
	}

	// without -ws: the pages as they are, no route
	srv, _ := wsServer(t, config{static: dir, index: "index.html"})
	resp, _ := http.Get(srv.URL + "/")
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(b), "hogorun-ws") {
		t.Errorf("script without -ws: %q", b)
	}
	for _, path := range []string{"/hogorun-ws.js", "/ws"} {
		resp, _ := http.Get(srv.URL + path)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s without -ws: %d", path, resp.StatusCode)
		}
	}
}
