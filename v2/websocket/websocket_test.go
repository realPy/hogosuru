//go:build js && wasm

package websocket_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/websocket"
)

func TestConn(t *testing.T) {
	c, err := websocket.Dial("/echo")
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	refs := core.LiveRefs()
	if c, err = websocket.Dial("/echo"); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("é", 1000)
	for _, s := range []string{"hello", "", long} {
		if err := c.Write(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.WriteBytes([]byte{0, 255}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hello", "", long} {
		if m, err := c.Read(); err != nil || m.Binary || m.Text != want {
			t.Fatal(m, err)
		}
	}
	if m, err := c.Read(); err != nil || !m.Binary || string(m.Data) != "\x00\xff" {
		t.Fatal(m, err)
	}
	c.Write("last")
	c.Write("close")
	if m, err := c.Read(); err != nil || m.Text != "last" {
		t.Fatal(m, err)
	}
	var closed *websocket.Closed
	for range 2 {
		if _, err = c.Read(); !errors.As(err, &closed) || closed.Code != 4000 || closed.Reason != "bye" {
			t.Fatal(err)
		}
	}
	if c.Write("x") == nil {
		t.Fatal("expected an error")
	}
	c.Close()
	c.Close()
	if n := core.LiveRefs(); n != refs {
		t.Errorf("refs: %d -> %d", refs, n)
	}
}

func TestCloseWhileReading(t *testing.T) {
	c, err := websocket.Dial("/echo")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan error)
	go func() { _, err := c.Read(); got <- err }()
	c.Write("x")
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	go func() { _, err := c.Read(); got <- err }()
	c.Close()
	if err := <-got; err != io.EOF {
		t.Fatal(err)
	}
}

func TestRefused(t *testing.T) {
	if _, err := websocket.Dial("/nope"); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := websocket.Dial("ftp://localhost"); err == nil {
		t.Fatal("expected an error")
	}
}
