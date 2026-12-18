//go:build js && wasm

package worker_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/worker"
)

// The worker is the program of the tests itself.
func TestMain(m *testing.M) {
	if worker.Inside() {
		time.Sleep(50 * time.Millisecond) // the first message is already there
		p := worker.Page()
		p.OnMessage(func(msg core.Ref) {
			if s, err := msg.Text(); err == nil {
				p.Post(core.String(strings.ToUpper(s)))
				return
			}
			b, _ := msg.Bytes()
			p.Post(core.Int(len(b)))
		})
		select {}
	}
	os.Exit(m.Run())
}

func TestWorker(t *testing.T) {
	if worker.Inside() {
		t.Fatal("not in a worker")
	}
	w, err := worker.Start("prog.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Terminate()
	failed := make(chan error, 1)
	w.OnError(func(err error) { failed <- err })
	got := make(chan string, 10)
	stop, err := w.OnMessage(func(msg core.Ref) {
		if s, err := msg.Text(); err == nil {
			got <- s
		} else {
			f, _ := msg.Float()
			got <- strings.Repeat(".", int(f))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, msg := range []struct {
		arg  core.Arg
		want string
	}{{core.String("héllo"), "HÉLLO"}, {core.String("b"), "B"}, {core.Bytes(make([]byte, 3)), "..."}} {
		if err := w.Post(msg.arg); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-got:
			if s != msg.want {
				t.Fatalf("got %s", s)
			}
		case err := <-failed:
			t.Fatal(err)
		case <-time.After(20 * time.Second):
			t.Fatal("no answer")
		}
	}
}

func TestMissing(t *testing.T) {
	w, err := worker.Start("testdata/nope.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Terminate()
	failed := make(chan error, 1)
	w.OnError(func(err error) { failed <- err })
	select {
	case err := <-failed:
		if !strings.Contains(err.Error(), "404") {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no error")
	}
}
