//go:build js && wasm

package core

import "unsafe"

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
	return NewCallback(func(args []Ref) Arg {
		if len(args) == 0 {
			f(Null)
		} else {
			f(args[0])
		}
		return Arg{}
	})
}

var nLength = N("length")

// NewCallback returns a JavaScript function calling f with all its arguments,
// only valid during the call, and returning its result.
func NewCallback(f func(args []Ref) Arg) Func {
	id := register(func(list Ref, _ bool) {
		v := f(arguments(list))
		if v.kind != 0 {
			jsResult(unsafe.Pointer(&v))
		}
	})
	out := alloc()
	jsFunc(uint32(out), id)
	return Func{out, id}
}

// arguments returns the items of an array, belonging to it.
func arguments(list Ref) []Ref {
	n, _ := list.GetInt(nLength)
	args := make([]Ref, n)
	for i := range args {
		args[i], _ = list.AtOwned(i)
	}
	return args
}

// NewPromise returns a JavaScript promise, settled with the result of f, which
// runs in a goroutine and may wait. The scope is closed after that: it may own
// the result.
func NewPromise(f func(s *Scope) (Arg, error)) (Ref, error) {
	ctor, err := Global.GetOwned(nPromise)
	if err != nil {
		return Null, err
	}
	var resolve, reject Ref
	fn := NewCallback(func(args []Ref) Arg {
		resolve, _ = args[0].Dup()
		reject, _ = args[1].Dup()
		return Arg{}
	})
	defer fn.Release()
	p, err := ctor.New(fn.Ref.Arg())
	if err != nil {
		return Null, err
	}
	go func() {
		var s Scope
		defer s.Close()
		v, err := f(&s)
		settle := resolve
		if err != nil {
			settle = reject
			e, _ := newError(err.Error())
			defer e.Release()
			v = e.Arg()
		}
		r, _ := settle.Invoke(v)
		r.Release()
		resolve.Release()
		reject.Release()
	}()
	return p, nil
}

var (
	nPromise = N("Promise")
	nError   = N("Error")
)

func newError(message string) (Ref, error) {
	ctor, err := Global.GetOwned(nError)
	if err != nil {
		return Null, err
	}
	return ctor.New(String(message))
}

// DefineElement declares a custom element. f receives its events: "connected",
// "disconnected" and "attribute", the last one with the name and the new value
// of one of attrs. The element is only valid during the call. It is for ever:
// browsers do not allow to undefine an element. See package ui.
func DefineElement(name string, attrs []string, f func(event string, element, attr, value Ref)) error {
	list := make([]Arg, len(attrs))
	for i, a := range attrs {
		list[i] = String(a)
	}
	id := register(func(v Ref, _ bool) {
		args := append(arguments(v), Null, Null)
		event, _ := args[0].Text()
		f(event, args[1], args[2], args[3])
	})
	arg := Array(list...)
	jsDefine(name, unsafe.Pointer(&arg), id)
	if err := check(); err != nil {
		delete(callbacks, id)
		return err
	}
	return nil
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
			err, v = v.Err(), Null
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
