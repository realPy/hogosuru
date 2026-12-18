//go:build js && wasm

package worker

import (
	"errors"

	"github.com/realPy/hogosuru/v2/core"
)

// Script is the address of hogosuru-worker.js.
var Script = "hogosuru-worker.js"

var (
	nDocument  = core.N("document")
	nWorker    = core.N("Worker")
	nType      = core.N("type")
	nPost      = core.N("postMessage")
	nMessage   = core.N("message")
	nError     = core.N("error")
	nData      = core.N("data")
	nTerminate = core.N("terminate")
	nEarly     = core.N("hogosuruEarly")
	nLength    = core.N("length")
	nEncode    = core.N("encodeURIComponent")
)

// Inside reports whether the program runs in a worker.
func Inside() bool {
	d, err := core.Global.GetOwned(nDocument)
	return err == nil && d.IsNull()
}

// Port exchanges messages with the other side.
type Port struct{ ref core.Ref }

// Post sends a copy of msg: any core.Arg, such as a core.String or the Arg of a
// core.Fields. The objects of transfer, such as an ArrayBuffer, are moved
// instead of being copied.
func (p Port) Post(msg core.Arg, transfer ...core.Ref) error {
	if len(transfer) == 0 {
		return p.ref.Call(nPost, msg)
	}
	args := make([]core.Arg, len(transfer))
	for i, r := range transfer {
		args[i] = r.Arg()
	}
	return p.ref.Call(nPost, msg, core.Array(args...))
}

// OnMessage calls f for each message, which is only valid during the call.
func (p Port) OnMessage(f func(msg core.Ref)) (stop func(), err error) {
	l, err := p.ref.Listen(nMessage, 0, func(e core.Ref) {
		if d, err := e.GetOwned(nData); err == nil {
			f(d)
		}
	})
	if err != nil || p.ref != core.Global {
		return l.Stop, err
	}
	// The messages received while the program was starting.
	early, err := core.Global.CallRef(nEarly)
	if err != nil {
		return l.Stop, err
	}
	defer early.Release()
	n, err := early.GetInt(nLength)
	for i := 0; i < n && err == nil; i++ {
		var d core.Ref
		if d, err = early.AtOwned(i); err == nil {
			f(d)
		}
	}
	return l.Stop, err
}

// Page returns the link of a worker to the page.
func Page() Port { return Port{core.Global} }

// Worker is a worker seen from the page.
type Worker struct {
	Port
	scope core.Scope
}

// Start runs the program at the address wasm in a new worker.
func Start(wasm string) (*Worker, error) {
	ctor, err := core.Global.GetOwned(nWorker)
	if err != nil {
		return nil, err
	}
	if ctor.IsNull() {
		return nil, errors.New("worker: no Worker in this browser")
	}
	escaped, err := core.Global.CallString(nEncode, core.String(wasm))
	if err != nil {
		return nil, err
	}
	var o core.Fields
	o.Add(nType, core.String("module"))
	ref, err := ctor.New(core.String(Script+"?wasm="+escaped), o.Arg())
	if err != nil {
		return nil, err
	}
	return &Worker{Port: Port{ref}}, nil
}

// OnError calls f if the program cannot be loaded, or with the JavaScript
// errors of the worker.
func (w *Worker) OnError(f func(error)) error {
	return w.scope.Listen(w.ref, nError, 0, func(e core.Ref) {
		msg, err := e.GetString(nMessage)
		if err != nil || msg == "" {
			msg = "cannot load the worker"
		}
		f(errors.New("worker: " + msg))
	})
}

// Terminate stops the worker.
func (w *Worker) Terminate() {
	w.scope.Close()
	w.ref.Call(nTerminate)
	w.ref.Release()
}
