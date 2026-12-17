//go:build js && wasm

// Package dom gives access to the DOM and to the events of the browser. Most of
// it is generated from the definitions of the specifications.
//
// # Types
//
// A type derived from another embeds it: an HTMLInputElement has the methods of
// HTMLElement, Element and Node. A function taking any node asks for an AnyNode,
// and so on. Use As to go from a type to a derived one.
//
// # Attributes
//
// Reading an attribute returns its value, or the zero value if the browser does
// not know it. For an attribute that can be null, a second result tells if it
// is set; a null object is IsNull. As with a nil pointer, reading an attribute
// of a null or released object panics.
//
// Setting an attribute returns an error, as calling a method does.
//
// # Ownership
//
// What an attribute returns belongs to the object it was read from, and is
// released with it. What a method returns belongs to the caller, who must
// release it:
//
//	e, err := dom.Doc().QuerySelector("#name")
//	if err != nil {
//		return err
//	}
//	defer e.Release()
//	e.ClassList().Add("seen") // nothing to release
//
// An event is released when its listener returns, so is what it contains: use
// Dup to keep the target of an event.
//
// # Optional arguments
//
// The only optional argument of a method is variadic: pass it or not. With
// several of them, there are two methods, such as Open and OpenWith.
package dom

import (
	"iter"

	"github.com/realPy/hogosuru/v2/core"
)

//go:generate go run ../internal/domgen

// object is the root of all the types.
type object struct{ core.Ref }

func (o object) ref() core.Ref      { return o.Ref }
func (o *object) setRef(r core.Ref) { o.Ref = r }

// Object is any object of this package.
type Object interface{ ref() core.Ref }

type wrapper[T any] interface {
	*T
	setRef(core.Ref)
	ctor() *core.Name
}

// Wrap gives the type T to r, without any check.
func Wrap[T any, P wrapper[T]](r core.Ref) T {
	var v T
	P(&v).setRef(r)
	return v
}

// As converts o to the type T, if it is one:
//
//	input, ok := dom.As[dom.HTMLInputElement](e.Target())
//
// Both designate the same reference: release only one of them.
func As[T any, P wrapper[T]](o Object) (T, bool) {
	var v T
	ok := false
	if r := o.ref(); r != core.Null {
		var err error
		ok, err = r.IsA(P(&v).ctor())
		must(P(&v).ctor(), err)
		if ok {
			P(&v).setRef(r)
		}
	}
	return v, ok
}

// Win returns the window.
func Win() Window { return Wrap[Window](core.Global) }

// Doc returns the document.
func Doc() Document { return Wrap[Document](core.Document) }

// Ptr returns a pointer to v, for the options whose default is not zero.
func Ptr[T any](v T) *T { return &v }

// NodeOrText is a node, or a Str.
type NodeOrText interface{ nodeOrText() core.Arg }

// Str is a text given where a node is expected:
//
//	p.Append(dom.Str("Hello "), name)
type Str string

func (s Str) nodeOrText() core.Arg  { return core.String(string(s)) }
func (n Node) nodeOrText() core.Arg { return n.Ref.Arg() }

// Hidden reports whether the element has the hidden attribute.
func (o HTMLElement) Hidden() bool {
	r, err := o.Ref.Get(n_hidden)
	must(n_hidden, err)
	defer r.Release()
	// "until-found" is the only other value.
	v, err := r.Bool()
	return v || err != nil && !core.IsNull(err)
}

// SetHidden shows or hides the element.
func (o HTMLElement) SetHidden(v bool) error { return o.Ref.Set(n_hidden, core.Bool(v)) }

// RequestAnimationFrame calls f before the next repaint, with the time in ms.
func (o Window) RequestAnimationFrame(f func(t float64)) error {
	var fn core.Func
	fn = core.NewFunc(func(arg core.Ref) {
		fn.Release()
		t, _ := arg.Float()
		f(t)
	})
	err := o.Ref.Call(n_requestAnimationFrame, fn.Ref.Arg())
	if err != nil {
		fn.Release()
	}
	return err
}

// Promise is a result to wait for.
type Promise[T any] struct {
	core.Ref
	convert func(core.Ref) (T, error)
}

// Await waits for the result, and releases the promise. It must not be called
// from a listener: start a goroutine.
func (p Promise[T]) Await() (T, error) {
	r, err := p.Ref.Await()
	p.Release()
	if err != nil {
		var zero T
		return zero, err
	}
	return p.convert(r)
}

// The functions below are called by the generated code.

func must(n *core.Name, err error) {
	if err != nil && !core.IsNull(err) {
		panic("dom: " + n.String() + ": " + err.Error())
	}
}

func getString(r core.Ref, n *core.Name) string {
	v, err := r.GetString(n)
	must(n, err)
	return v
}

func getStringOK(r core.Ref, n *core.Name) (string, bool) {
	v, err := r.GetString(n)
	must(n, err)
	return v, err == nil
}

func getFloat(r core.Ref, n *core.Name) float64 {
	v, err := r.GetFloat(n)
	must(n, err)
	return v
}

func getFloatOK(r core.Ref, n *core.Name) (float64, bool) {
	v, err := r.GetFloat(n)
	must(n, err)
	return v, err == nil
}

func getBool(r core.Ref, n *core.Name) bool {
	v, err := r.GetBool(n)
	must(n, err)
	return v
}

func getBoolOK(r core.Ref, n *core.Name) (bool, bool) {
	v, err := r.GetBool(n)
	must(n, err)
	return v, err == nil
}

func getOwned(r core.Ref, n *core.Name) core.Ref {
	v, err := r.GetOwned(n)
	must(n, err)
	return v
}

func getStrings(r core.Ref, n *core.Name) []string {
	a, err := r.Get(n)
	must(n, err)
	v, err := list(a, err, toString)
	must(n, err)
	return v
}

func orNull[T any](v T, err error) (T, bool, error) {
	if core.IsNull(err) {
		return v, false, nil
	}
	return v, err == nil, err
}

func argOf(o Object) core.Arg {
	if o == nil {
		return core.Null.Arg()
	}
	return o.ref().Arg()
}

// enumArg leaves the choice of an unset value to the browser.
func enumArg[T ~string](v T) core.Arg {
	if v == "" {
		return core.Arg{}
	}
	return core.String(string(v))
}

func listArg[T any](list []T, f func(T) core.Arg) core.Arg {
	args := make([]core.Arg, len(list))
	for i, v := range list {
		args[i] = f(v)
	}
	return core.Array(args...)
}

func listen(r core.Ref, n *core.Name, opts []core.ListenOption, f func(core.Ref)) core.Listener {
	var o core.ListenOption
	for _, opt := range opts {
		o |= opt
	}
	l, err := r.Listen(n, o, f)
	must(n, err)
	return l
}

func create(tag *core.Name) core.Ref {
	r, err := core.Document.CallRef(n_createElement, core.String(tag.String()))
	must(tag, err)
	return r
}

func construct(n *core.Name, args ...core.Arg) (core.Ref, error) {
	c, err := core.Global.Get(n)
	if err != nil {
		return core.Null, err
	}
	defer c.Release()
	return c.New(args...)
}

// The conversions take the ownership of r.

func to[T any, P wrapper[T]](r core.Ref) (T, error) { return Wrap[T, P](r), nil }

func toRef(r core.Ref) (core.Ref, error) { return r, nil }

func toVoid(r core.Ref) (struct{}, error) {
	r.Release()
	return struct{}{}, nil
}

func toString(r core.Ref) (string, error) {
	defer r.Release()
	return r.Text()
}

func toBool(r core.Ref) (bool, error) {
	defer r.Release()
	return r.Bool()
}

func toBytes(r core.Ref) ([]byte, error) {
	defer r.Release()
	return r.Bytes()
}

// takeString leaves r to its owner.
func takeString(r core.Ref) (string, error) { return r.Text() }

// list converts an array, and releases it.
func list[T any](r core.Ref, err error, convert func(core.Ref) (T, error)) ([]T, error) {
	if err != nil || r == core.Null {
		return nil, err
	}
	defer r.Release()
	n, err := r.GetInt(n_length)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, n)
	for i := range n {
		e, err := r.At(i)
		if err != nil {
			return nil, err
		}
		v, err := convert(e)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func all[T any](r core.Ref, convert func(core.Ref) (T, error)) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := 0; i < int(getFloat(r, n_length)); i++ {
			e, err := r.AtOwned(i)
			must(n_length, err)
			v, err := convert(e)
			must(n_length, err)
			if !yield(i, v) {
				return
			}
		}
	}
}
