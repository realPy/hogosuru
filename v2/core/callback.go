//go:build js && wasm

package core

type callback func(arg Ref, rejected bool)

var (
	callbacks = map[uint32]callback{}
	// Ids are never reused: a late call cannot reach another callback.
	lastCallback uint32
)

func register(f callback) uint32 {
	lastCallback++
	callbacks[lastCallback] = f
	return lastCallback
}

func unregister(id uint32) {
	if _, ok := callbacks[id]; ok {
		delete(callbacks, id)
		jsUnlisten(id)
	}
}

//go:wasmexport hogosuru_call
func onCall(id, token, rejected uint32) {
	out := alloc()
	arg, _ := keep(out, jsArg(uint32(out), token))
	if f := callbacks[id]; f != nil {
		f(arg, rejected != 0)
	}
	arg.Release()
}

// ListenOption configures an event listener; options are combined with |.
type ListenOption uint32

const (
	Capture ListenOption = 1 << iota
	Once
	Passive
)

// Listener is a registered event listener.
type Listener struct{ id uint32 }

// Listen calls f for each event. The event is only valid during the call.
// Stop must be called to free the listener, even with Once.
func (r Ref) Listen(event *Name, opts ListenOption, f func(event Ref)) (Listener, error) {
	id := register(func(e Ref, _ bool) { f(e) })
	jsListen(uint32(r), event.get(), id, uint32(opts))
	if err := check(); err != nil {
		delete(callbacks, id)
		return Listener{}, err
	}
	return Listener{id}, nil
}

// Stop removes the listener. It may be called from the listener itself, and
// more than once.
func (l Listener) Stop() { unregister(l.id) }

// Func is a Go function callable by JavaScript.
type Func struct {
	Ref Ref
	id  uint32
}

// NewFunc returns a JavaScript function calling f with its first argument, only
// valid during the call. It returns undefined to JavaScript.
func NewFunc(f func(arg Ref)) Func {
	id := register(func(a Ref, _ bool) { f(a) })
	out := alloc()
	jsFunc(uint32(out), id)
	return Func{out, id}
}

// Release frees the function. JavaScript may still call it, without effect.
func (f Func) Release() {
	unregister(f.id)
	f.Ref.Release()
}

// Then calls f once the promise r is settled. The value is only valid during
// the call. It frees itself.
func (r Ref) Then(f func(value Ref, err error)) error {
	var id uint32
	id = register(func(v Ref, rejected bool) {
		unregister(id)
		var err error
		if rejected {
			jsSetErr(uint32(v))
			err = lastError()
			v = Null
		}
		f(v, err)
	})
	jsThen(uint32(r), id)
	if err := check(); err != nil {
		delete(callbacks, id)
		return err
	}
	return nil
}

// Await waits for the promise r. It must not be called from a callback, which
// cannot block: start a goroutine.
func (r Ref) Await() (Ref, error) {
	type settled struct {
		v   Ref
		err error
	}
	ch := make(chan settled, 1)
	err := r.Then(func(v Ref, err error) {
		if err == nil && v != Null {
			v, err = v.Dup()
		}
		ch <- settled{v, err}
	})
	if err != nil {
		return Null, err
	}
	s := <-ch
	return s.v, s.err
}

// Scope releases together everything attached to it, such as the resources of
// a component. The zero Scope is ready to use.
type Scope struct{ cleanups []func() }

// Own releases r with the scope, and returns r.
func (s *Scope) Own(r Ref) Ref {
	s.Defer(r.Release)
	return r
}

// Listen is Ref.Listen, stopped with the scope.
func (s *Scope) Listen(r Ref, event *Name, opts ListenOption, f func(event Ref)) error {
	l, err := r.Listen(event, opts, f)
	if err == nil {
		s.Defer(l.Stop)
	}
	return err
}

// Defer calls f when the scope is closed.
func (s *Scope) Defer(f func()) { s.cleanups = append(s.cleanups, f) }

// Close releases everything, last attached first. The scope can be reused.
func (s *Scope) Close() {
	c := s.cleanups
	s.cleanups = nil
	for i := len(c) - 1; i >= 0; i-- {
		c[i]()
	}
}
