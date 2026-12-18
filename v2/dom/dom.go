//go:build js && wasm

package dom

import (
	"iter"

	"github.com/realPy/hogosuru/v2/core"
)

// object is the root of all the types. It has few methods, rather than the ones
// of core.Ref: the compiler repeats them for each type.
type object struct {
	// Ref gives access to what this package does not cover.
	Ref core.Ref
}

func (o object) ref() core.Ref      { return o.Ref }
func (o *object) setRef(r core.Ref) { o.Ref = r }

// Release forgets the object, and what its attributes have returned.
func (o object) Release() { o.Ref.Release() }

// IsNull reports whether there is no object.
func (o object) IsNull() bool { return o.Ref.IsNull() }

// Arg converts the object to an argument of package core.
func (o object) Arg() core.Arg { return o.Ref.Arg() }

// Object is any object of this package.
type Object interface{ ref() core.Ref }

// Wrapper is implemented by the pointers to the types of this package.
type Wrapper[T any] interface {
	*T
	setRef(core.Ref)
	ctor() *core.Name
}

// Wrap gives the type T to r, without any check.
func Wrap[T any, P Wrapper[T]](r core.Ref) T {
	var v T
	P(&v).setRef(r)
	return v
}

// As converts o to the type T, if it is one:
//
//	input, ok := dom.As[dom.HTMLInputElement](e.Target())
//
// Both designate the same reference: release only one of them.
func As[T any, P Wrapper[T]](o Object) (T, bool) {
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

// Parent is a node in which elements can be searched: a Document, an Element or
// a DocumentFragment.
type Parent interface {
	AnyNode
	QuerySelector(selectors string) (Element, error)
	QuerySelectorAll(selectors string) (NodeList, error)
}

// ElementOf returns any element as an Element, with the same reference.
func ElementOf(e AnyElement) Element { return Wrap[Element](e.ref()) }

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

// Context2D returns the context drawing in two dimensions.
func (o HTMLCanvasElement) Context2D(options ...CanvasRenderingContext2DSettings) (CanvasRenderingContext2D, error) {
	return context[CanvasRenderingContext2D](o.Ref, "2d", options)
}

// WebGL returns the context drawing with WebGL. It is null if not available.
func (o HTMLCanvasElement) WebGL(options ...WebGLContextAttributes) (WebGLRenderingContext, error) {
	return context[WebGLRenderingContext](o.Ref, "webgl", options)
}

// WebGL2 returns the context drawing with WebGL 2. It is null if not available.
func (o HTMLCanvasElement) WebGL2(options ...WebGLContextAttributes) (WebGL2RenderingContext, error) {
	return context[WebGL2RenderingContext](o.Ref, "webgl2", options)
}

// WebGPU returns the context drawing with WebGPU. It is null if not available.
func (o HTMLCanvasElement) WebGPU() (GPUCanvasContext, error) {
	return context[GPUCanvasContext, CanvasRenderingContext2DSettings](o.Ref, "webgpu", nil)
}

// Context2D returns the context drawing in two dimensions.
func (o OffscreenCanvas) Context2D(options ...CanvasRenderingContext2DSettings) (OffscreenCanvasRenderingContext2D, error) {
	return context[OffscreenCanvasRenderingContext2D](o.Ref, "2d", options)
}

func context[T any, O interface{ arg() core.Arg }, P Wrapper[T]](canvas core.Ref, name string, options []O) (T, error) {
	args := []core.Arg{core.String(name)}
	for _, o := range options {
		args = append(args, o.arg())
	}
	r, err := canvas.CallRef(n_getContext, args...)
	return Wrap[T, P](r), err
}

// Each calls f for the files and the directories of a directory, until it
// returns an error. It waits: call it from a goroutine. The handles must be
// released.
func (o FileSystemDirectoryHandle) Each(f func(name string, handle FileSystemHandle) error) error {
	it, err := o.Ref.CallRef(n_entries)
	if err != nil {
		return err
	}
	defer it.Release()
	for {
		promise, err := it.CallRef(n_next)
		if err != nil {
			return err
		}
		step, err := promise.Await()
		promise.Release()
		if err != nil {
			return err
		}
		done, err := step.GetBool(n_done)
		if err != nil || done {
			step.Release()
			return err
		}
		entry, err := step.GetOwned(n_value)
		var name string
		if err == nil {
			var r core.Ref
			r, err = entry.At(0)
			name, err = convert(r, err, toString)
		}
		var h FileSystemHandle
		if err == nil {
			h.Ref, err = entry.At(1)
		}
		step.Release()
		if err == nil {
			err = f(name, h)
		}
		if err != nil {
			return err
		}
	}
}

// NewSVG creates an SVG element, such as "circle". Use As with an SVGSVGElement
// or an SVGGraphicsElement for their methods; the attributes are set with
// SetAttribute.
func NewSVG(tag string) (v SVGElement, err error) {
	v.Ref, err = core.Document.CallRef(n_createElementNS, core.String("http://www.w3.org/2000/svg"), core.String(tag))
	return v, err
}

// Data returns the attribute data-name, and whether it is set.
func (o Element) Data(name string) (string, bool) {
	v, ok, err := o.GetAttribute("data-" + name)
	must(n_dataset, err)
	return v, ok
}

// SetData sets the attribute data-name.
func (o Element) SetData(name, value string) error { return o.SetAttribute("data-"+name, value) }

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
	Ref     core.Ref
	convert func(core.Ref) (T, error)
}

// Release forgets the promise. Await does it.
func (p Promise[T]) Release() { p.Ref.Release() }

// Arg converts the promise to an argument of package core.
func (p Promise[T]) Arg() core.Arg { return p.Ref.Arg() }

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

// static returns a global object, such as a constructor.
func static(n *core.Name) core.Ref {
	r, err := core.Global.GetOwned(n)
	must(n, err)
	return r
}

func recordArg[T any](m map[string]T, f func(T) core.Arg) core.Arg {
	var o core.Fields
	for k, v := range m {
		o = append(o, core.String(k), f(v))
	}
	return o.Arg()
}

// funcs are the functions given to a method.
type funcs struct {
	owner core.Ref // releases them
	once  bool     // only one is called, once
	list  []core.Func
}

func (fn *funcs) release() {
	for _, f := range fn.list {
		f.Release()
	}
	fn.list = nil
}

func (fn *funcs) arg(null bool, f func(a []core.Ref) core.Arg) core.Arg {
	if null {
		return core.Null.Arg()
	}
	c := core.NewCallback(func(a []core.Ref) core.Arg {
		if fn.once {
			fn.release()
		}
		return f(a)
	})
	fn.list = append(fn.list, c)
	if !fn.owner.IsNull() {
		fn.owner.OnRelease(c.Release)
	}
	return c.Ref.Arg()
}

// keep links the functions to the object constructed with them.
func (fn *funcs) keep(owner core.Ref, err error) {
	if err != nil {
		fn.release()
		return
	}
	owner.OnRelease(fn.release)
}

// argAt converts an argument of a function, which belongs to the call.
func argAt[T any](a []core.Ref, i int, f func(core.Ref) (T, error)) T {
	var v T
	if i < len(a) {
		v, _ = f(a[i])
	}
	return v
}

// itemsOf converts an array, to which the items belong.
func itemsOf[T any](f func(core.Ref) (T, error)) func(core.Ref) ([]T, error) {
	return func(r core.Ref) ([]T, error) {
		if r.IsNull() {
			return nil, nil
		}
		n, err := r.GetInt(n_length)
		out := make([]T, 0, n)
		for i := 0; i < n && err == nil; i++ {
			var e core.Ref
			if e, err = r.AtOwned(i); err == nil {
				var v T
				v, err = f(e)
				out = append(out, v)
			}
		}
		return out, err
	}
}

func restOf[T any](a []core.Ref, i int, f func(core.Ref) (T, error)) []T {
	var list []T
	for ; i < len(a); i++ {
		list = append(list, argAt(a, i, f))
	}
	return list
}

// The conversions take the ownership of r. They give the zero value for null.

func to[T any, P Wrapper[T]](r core.Ref) (T, error) { return Wrap[T, P](r), nil }

func toRef(r core.Ref) (core.Ref, error) { return r, nil }

func toVoid(r core.Ref) (struct{}, error) {
	r.Release()
	return struct{}{}, nil
}

func notNull[T any](v T, err error) (T, error) {
	if core.IsNull(err) {
		err = nil
	}
	return v, err
}

func toString(r core.Ref) (string, error) {
	defer r.Release()
	return notNull(r.Text())
}

func toEnum[T ~string](r core.Ref) (T, error) {
	s, err := toString(r)
	return T(s), err
}

func toBool(r core.Ref) (bool, error) {
	defer r.Release()
	return notNull(r.Bool())
}

func toNumber[T int | int64 | float64](r core.Ref) (T, error) {
	defer r.Release()
	f, err := notNull(r.Float())
	return T(f), err
}

func toBytes(r core.Ref) ([]byte, error) {
	if r.IsNull() {
		return nil, nil
	}
	defer r.Release()
	return r.Bytes()
}

type decoder[T any] interface {
	*T
	decode(core.Ref) error
}

func toDict[T any, P decoder[T]](r core.Ref) (T, error) {
	var v T
	if r.IsNull() {
		return v, nil
	}
	defer r.Release()
	err := P(&v).decode(r)
	return v, err
}

// takeString leaves r to its owner.
func takeString(r core.Ref) (string, error) { return r.Text() }

// convert converts the result of a call.
func convert[T any](r core.Ref, err error, f func(core.Ref) (T, error)) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return f(r)
}

func read[T any](r core.Ref, n *core.Name, f func(core.Ref) (T, error)) (T, error) {
	v, err := r.Get(n)
	return convert(v, err, f)
}

func readPointer[T any](r core.Ref, n *core.Name, f func(core.Ref) (T, error)) (*T, error) {
	v, err := r.Get(n)
	if err != nil || v.IsNull() {
		return nil, err
	}
	x, err := f(v)
	return &x, err
}

func getWith[T any](r core.Ref, n *core.Name, f func(core.Ref) (T, error)) T {
	v, err := read(r, n, f)
	must(n, err)
	return v
}

// getList reads an attribute being an array. The items belong to r.
func getList[T any](r core.Ref, n *core.Name, f func(core.Ref) (T, error)) []T {
	a := getOwned(r, n)
	if a.IsNull() {
		return nil
	}
	size, err := a.GetInt(n_length)
	must(n, err)
	out := make([]T, size)
	for i := range out {
		e, err := a.AtOwned(i)
		must(n, err)
		out[i], err = f(e)
		must(n, err)
	}
	return out
}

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

// values iterates over a copy of an iterable object.
func values[T any](r core.Ref, f func(core.Ref) (T, error)) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		a, err := static(n_Array).CallRef(n_from, r.Arg())
		must(n_from, err)
		list, err := list(a, nil, f)
		must(n_from, err)
		for i, v := range list {
			if !yield(i, v) {
				return
			}
		}
	}
}

func pairs[K, V any](r core.Ref, key func(core.Ref) (K, error), value func(core.Ref) (V, error)) iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		entries, err := r.CallRef(n_entries)
		must(n_entries, err)
		a, err := static(n_Array).CallRef(n_from, entries.Arg())
		entries.Release()
		must(n_from, err)
		defer a.Release()
		n, err := a.GetInt(n_length)
		must(n_length, err)
		for i := range n {
			e, err := a.AtOwned(i)
			must(n_entries, err)
			k, err := e.At(0)
			kv, err := convert(k, err, key)
			must(n_entries, err)
			v, err := e.At(1)
			vv, err := convert(v, err, value)
			must(n_entries, err)
			if !yield(kv, vv) {
				return
			}
		}
	}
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
