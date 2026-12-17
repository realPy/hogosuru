//go:build js && wasm

package core

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var (
	nBody      = N("body")
	nText      = N("textContent")
	nHTML      = N("innerHTML")
	nClick     = N("click")
	nButton    = N("button")
	nDiv       = N("div")
	nCreate    = N("createElement")
	nArray     = N("Array")
	nObject    = N("Object")
	nTitle     = N("title")
	nX         = N("x")
	nNope      = N("nope")
	nSetTimer  = N("setTimeout")
	nQuery     = N("querySelector")
	nPush      = N("push")
	nJoin      = N("join")
	nU8        = N("Uint8Array")
	nIncludes  = N("includes")
	nIndexOf   = N("indexOf")
	nReject    = N("reject")
	nResolve   = N("resolve")
	nAppend    = N("append")
	nChecked   = N("checked")
	nType      = N("type")
	nInput     = N("input")
	nOuterHTML = N("outerHTML")
	nTypeError = N("TypeError")
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// noLeak fails the test if it does not release all its refs and callbacks.
func noLeak(t *testing.T) {
	refs, cbs := LiveRefs(), len(callbacks)
	t.Cleanup(func() {
		if LiveRefs() != refs || len(callbacks) != cbs {
			t.Errorf("leak: refs %d -> %d, callbacks %d -> %d", refs, LiveRefs(), cbs, len(callbacks))
		}
	})
}

func global(t *testing.T, s *Scope, n *Name) Ref {
	t.Helper()
	return s.Own(must[Ref](t)(Global.Get(n)))
}

func element(t *testing.T, s *Scope, tag string) Ref {
	t.Helper()
	return s.Own(must[Ref](t)(Document.CallRef(nCreate, String(tag))))
}

func TestProperties(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	o := s.Own(must[Ref](t)(global(t, &s, nObject).New()))

	for _, v := range []string{"", "hello", "té😀\x00b", strings.Repeat("a", 2048), strings.Repeat("a", 2049), strings.Repeat("é", 2000), strings.Repeat("😀", 5000)} {
		ok(t, o.SetString(nX, v))
		if got := must[string](t)(o.GetString(nX)); got != v {
			t.Fatalf("string of %d bytes: got %d bytes", len(v), len(got))
		}
	}
	for _, v := range []float64{0, -1.5, 1e300, 1 << 40} {
		ok(t, o.Set(nX, Float(v)))
		eq(t, must[float64](t)(o.GetFloat(nX)), v)
	}
	ok(t, o.Set(nX, Int(-42)))
	eq(t, must[int](t)(o.GetInt(nX)), -42)
	ok(t, o.Set(nX, Bool(true)))
	eq(t, must[bool](t)(o.GetBool(nX)), true)

	for _, v := range []Arg{{}, Null.Arg()} {
		ok(t, o.Set(nX, v))
		eq(t, must[Ref](t)(o.Get(nX)), Null)
		if _, err := o.GetString(nX); !errors.Is(err, ErrNull) {
			t.Fatalf("got %v, want ErrNull", err)
		}
	}
}

func TestErrors(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	div := element(t, &s, "div")
	long := strings.Repeat("z", 5000)
	for name, f := range map[string]func() error{
		"TypeError: nope is not a function":          func() error { return div.Call(nNope) },
		"SyntaxError":                                func() error { _, err := div.CallRef(nQuery, String("!")); return err },
		"hogosuru: value is null or undefined":       func() error { _, err := div.GetInt(nNope); return err },
		"TypeError: expected a boolean, got string":  func() error { _, err := div.GetBool(nText); return err },
		"TypeError: expected a string, got function": func() error { _, err := div.GetString(nAppend); return err },
		"TypeError: Cannot read properties of null":  func() error { _, err := Null.Get(nX); return err },
		long: func() error { return div.Call(N(long)) },
	} {
		err := f()
		var e *Error
		if !(errors.As(err, &e) || err == ErrNull) || !strings.Contains(err.Error(), name) {
			t.Errorf("got %v, want %.80s", err, name)
		}
	}
	// An error must not stick.
	ok(t, div.SetString(nText, "fine"))
}

func TestReleasedRef(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	a := must[Ref](t)(Document.CallRef(nCreate, String("div")))
	a.Release()
	a.Release()
	b := element(t, &s, "div")
	eq(t, a&indexMask, b&indexMask) // the index is reused...
	if err := a.SetString(nText, "x"); err == nil || !strings.Contains(err.Error(), "released") {
		t.Fatalf("released ref: got %v", err) // ...but the old ref is refused
	}
	a.Release()
	ok(t, b.SetString(nText, "x"))
	Global.Release()
	Document.Release()
	eq(t, must[Ref](t)(Global.Get(nNope)), Null)
}

func TestCalls(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	array := global(t, &s, nArray)
	a := s.Own(must[Ref](t)(array.New()))
	ok(t, a.Call(nPush, String("é"), Int(2), Bool(false), a.Arg(), Null.Arg(), Arg{}))
	eq(t, must[int](t)(a.GetInt(nLength)), 6)
	eq(t, must[bool](t)(a.CallBool(nIncludes, a.Arg())), true)
	eq(t, must[float64](t)(a.CallFloat(nIndexOf, Int(2))), 1)
	self := s.Own(must[Ref](t)(a.At(3)))
	eq(t, must[int](t)(self.GetInt(nLength)), 6)
	eq(t, must[bool](t)(a.InstanceOf(array)), true)
	eq(t, must[bool](t)(a.InstanceOf(global(t, &s, nPromise))), false)

	b := s.Own(must[Ref](t)(array.Invoke(String("x"), String("y"))))
	eq(t, must[string](t)(b.CallString(nJoin, String("-"))), "x-y")
}

func TestNested(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	var in, f Fields
	in.Add(nX, Array(Int(1), String("é"), Array()))
	f.Add(nTitle, String("t"))
	f.Add(nObject, in.Arg())
	json := global(t, &s, N("JSON"))
	eq(t, must[string](t)(json.CallString(N("stringify"), f.Arg())), `{"title":"t","Object":{"x":[1,"é",[]]}}`)
	v := s.Own(must[Ref](t)(json.CallRef(N("parse"), String(`"txt"`))))
	eq(t, must[string](t)(v.Text()), "txt")
}

func TestOwned(t *testing.T) {
	noLeak(t)
	nFirst := N("firstChild")
	p := must[Ref](t)(Document.CallRef(nCreate, String("div")))
	ok(t, p.SetString(nHTML, "<b><i></i></b><u></u>"))
	a := must[Ref](t)(p.GetOwned(nFirst))
	i := must[Ref](t)(a.GetOwned(nFirst))
	n := LiveRefs()
	for range 100 {
		eq(t, must[Ref](t)(p.GetOwned(nFirst)), a)
	}
	eq(t, LiveRefs(), n)
	ok(t, a.Call(N("remove")))
	b := must[Ref](t)(p.GetOwned(nFirst))
	eq(t, must[string](t)(a.GetString(N("nodeName"))), "B") // still designates the same node
	eq(t, must[string](t)(b.GetString(N("nodeName"))), "U")
	eq(t, must[bool](t)(b.IsA(N("HTMLElement"))), true)
	eq(t, must[bool](t)(b.IsA(nArray)), false)
	eq(t, must[bool](t)(b.IsA(nNope)), false)
	p.Release()
	if _, err := i.Get(nX); err == nil {
		t.Fatal("expected a released ref")
	}
}

func TestNoAliasing(t *testing.T) {
	noLeak(t)
	old := must[Ref](t)(Document.Dup())
	old.Release()
	for range 5000 {
		r := must[Ref](t)(Document.Dup())
		if r == old {
			t.Fatal("ref reused")
		}
		r.Release()
	}
}

func TestBytes(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	in := []byte{0, 1, 255}
	u := s.Own(must[Ref](t)(global(t, &s, nU8).New(Bytes(in))))
	in[0] = 9
	eq(t, string(must[[]byte](t)(u.Bytes())), "\x00\x01\xff")
	// From another frame, with its own constructors.
	frame := element(t, &s, "iframe")
	ok(t, s.Own(must[Ref](t)(Document.Get(nBody))).Call(nAppend, frame.Arg()))
	window := s.Own(must[Ref](t)(frame.Get(N("contentWindow"))))
	buffer := s.Own(must[Ref](t)(s.Own(must[Ref](t)(window.Get(N("ArrayBuffer")))).New(Int(3))))
	eq(t, len(must[[]byte](t)(buffer.Bytes())), 3)
	ok(t, frame.Call(N("remove")))
	if _, err := Document.Bytes(); err == nil {
		t.Fatal("expected an error")
	}
}

func TestListener(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	b := element(t, &s, "button")
	n := 0
	var l Listener
	// Click is synchronous: Go -> JS -> Go, growing the stack, -> JS.
	l = must[Listener](t)(b.Listen(nClick, 0, func(e Ref) {
		n += deep(5000)
		eq(t, must[string](t)(e.GetString(nType)), "click")
		if n == 2 {
			l.Stop()
		}
	}))
	for i := 0; i < 4; i++ {
		ok(t, b.Call(nClick))
	}
	eq(t, n, 2)
	l.Stop()
	if _, err := Null.Listen(nClick, 0, func(Ref) {}); err == nil {
		t.Fatal("expected an error")
	}
}

//go:noinline
func deep(n int) int {
	var pad [32]int
	if n == 0 {
		return 1
	}
	pad[n%32] = deep(n - 1)
	return pad[n%32]
}

// The callback comes from JavaScript while Go is idle, without any Go timer.
func TestGoroutineFromIdleCallback(t *testing.T) {
	noLeak(t)
	ch := make(chan time.Time)
	start := time.Now()
	f := NewFunc(func(Ref) { go func() { ch <- time.Now() }() })
	defer f.Release()
	ok(t, Global.Call(nSetTimer, f.Ref.Arg(), Int(20)))
	if d := (<-ch).Sub(start); d > time.Second {
		t.Fatalf("resumed after %v", d)
	}
}

func TestReleasedFunc(t *testing.T) {
	noLeak(t)
	called := false
	f := NewFunc(func(Ref) { called = true })
	ok(t, Global.Call(nSetTimer, f.Ref.Arg(), Int(0)))
	f.Release()
	time.Sleep(30 * time.Millisecond)
	eq(t, called, false)
}

func TestCallback(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	array := global(t, &s, nArray)
	a := s.Own(must[Ref](t)(array.Invoke(Int(3), Int(1), Int(2))))
	calls := 0
	compare := NewCallback(func(args []Ref) Arg {
		calls++
		x, _ := args[0].Float()
		y, _ := args[1].Float()
		if calls == 1 { // a call inside of the call must not change the result
			inner := NewCallback(func(args []Ref) Arg { return String("inner") })
			v := must[Ref](t)(inner.Ref.Invoke())
			eq(t, must[string](t)(v.Text()), "inner")
			v.Release()
			inner.Release()
		}
		return Float(y - x)
	})
	ok(t, a.Call(N("sort"), compare.Ref.Arg()))
	eq(t, must[string](t)(a.CallString(nJoin)), "3,2,1")
	compare.Release()

	nothing := NewCallback(func(args []Ref) Arg { eq(t, len(args), 0); return Arg{} })
	defer nothing.Release()
	eq(t, must[Ref](t)(nothing.Ref.Invoke()), Null)
}

func TestNewPromise(t *testing.T) {
	// The constructors belong to the window.
	p := must[Ref](t)(NewPromise(func(*Scope) (Arg, error) { return Arg{}, errors.New("no") }))
	_, err := p.Await()
	eq(t, err.Error(), "Error: no")
	p.Release()
	noLeak(t)
	p = must[Ref](t)(NewPromise(func(s *Scope) (Arg, error) {
		time.Sleep(time.Millisecond)
		o, err := Global.Get(nArray)
		return s.Own(o).Arg(), err
	}))
	defer p.Release()
	v := must[Ref](t)(p.Await())
	defer v.Release()
	ok(t, v.Call(N("of")))
}

func TestOnRelease(t *testing.T) {
	noLeak(t)
	n := 0
	for _, release := range []func(Ref){Ref.Release, func(r Ref) { var b Batch; b.Release(r); ok(t, b.Flush()) }} {
		r := must[Ref](t)(Document.Dup())
		r.OnRelease(func() { n++ })
		release(r)
		release(r)
	}
	eq(t, n, 2)
}

func TestDefineElement(t *testing.T) {
	got := ""
	ok(t, DefineElement("x-test", []string{"size"}, func(event string, e, attr, value Ref) {
		got += event
		if event == "attribute" {
			a, _ := attr.Text()
			v, _ := value.Text()
			got += "(" + a + "=" + v + ")"
		}
		got += " "
	}))
	if err := DefineElement("bad", nil, nil); err == nil {
		t.Fatal("expected an error")
	}
	noLeak(t)
	var s Scope
	defer s.Close()
	div, body := element(t, &s, "div"), s.Own(must[Ref](t)(Document.Get(nBody)))
	ok(t, body.Call(nAppend, div.Arg()))
	ok(t, div.SetString(nHTML, `<x-test size="3" other="4"></x-test>`))
	ok(t, div.SetString(nHTML, ""))
	ok(t, div.Call(N("remove")))
	eq(t, got, "attribute(size=3) connected disconnected ")
}

func TestAwait(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	p := global(t, &s, nPromise)

	body := s.Own(must[Ref](t)(Document.Get(nBody)))
	v := s.Own(must[Ref](t)(s.Own(must[Ref](t)(p.CallRef(nResolve, body.Arg()))).Await()))
	ok(t, v.SetString(nTitle, "x"))

	v = must[Ref](t)(s.Own(must[Ref](t)(p.CallRef(nResolve))).Await())
	eq(t, v, Null)

	te := s.Own(must[Ref](t)(global(t, &s, nTypeError).New(String("boom"))))
	_, err := s.Own(must[Ref](t)(p.CallRef(nReject, te.Arg()))).Await()
	if err == nil || err.Error() != "TypeError: boom" {
		t.Fatalf("got %v", err)
	}
	_, err = s.Own(must[Ref](t)(p.CallRef(nReject, String("plain")))).Await()
	if err == nil || err.Error() != "plain" {
		t.Fatalf("got %v", err)
	}
}

func TestBatch(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	root := element(t, &s, "div")
	tpl := must[Template](t)(NewTemplate(` <p $><b><!--$--></b>-<i $></i></p> `))
	defer tpl.Release()
	eq(t, tpl.Slots(), 3)

	var b Batch
	ok(t, b.Flush())
	b.CloneInto(tpl, root)
	b.SlotAttr(0, nTitle, "1st")
	b.SlotText(1, "é😀\xe2\x82<") // invalid UTF-8 must not shift the next texts
	b.SlotText(2, "end")
	p := b.Clone(tpl)
	i := b.SlotRef(2)
	b.Insert(root, p, Null)
	b.Text(i, "two")
	d := b.Element(nDiv)
	b.Attr(d, nTitle, "t")
	b.RemoveAttr(d, nTitle)
	txt := b.TextNode("node")
	b.Append(d, txt)
	b.Insert(root, d, p)
	ok(t, b.Flush())
	eq(t, must[string](t)(root.GetString(nHTML)),
		`<p title="1st"><b>é😀`+"��"+`&lt;</b>-<i>end</i></p><div>node</div><p><b></b>-<i>two</i></p>`)

	// The refs are ordinary ones, and live from one batch to the next.
	ok(t, i.SetString(nText, "three"))
	b.Remove(d)
	b.Text(i, "four")
	for _, r := range []Ref{d, txt, p, i} {
		b.Release(r)
	}
	ok(t, b.Flush())
	eq(t, strings.HasSuffix(must[string](t)(root.GetString(nHTML)), `</p><p><b></b>-<i>four</i></p>`), true)

	in := b.Element(nInput)
	b.Attr(in, nType, "checkbox")
	b.PropBool(in, nChecked, true)
	b.PropString(in, nTitle, "tip")
	ok(t, b.Flush())
	eq(t, must[bool](t)(in.GetBool(nChecked)), true)
	eq(t, must[string](t)(in.GetString(nOuterHTML)), `<input type="checkbox" title="tip">`)
	in.Release()
}

func TestBatchErrors(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	root := element(t, &s, "div")
	for _, html := range []string{"", "text", "<p></p><p></p>"} {
		if _, err := NewTemplate(html); err == nil {
			t.Errorf("template %q: expected an error", html)
		}
	}
	var b Batch
	b.Text(root, "done")
	b.SlotText(0, "x")
	b.Text(root, "lost")
	err := b.Flush()
	if err == nil || !strings.Contains(err.Error(), "op #2") {
		t.Fatalf("got %v", err)
	}
	eq(t, must[string](t)(root.GetString(nText)), "done")
	b.Text(root, "again")
	ok(t, b.Flush())
	eq(t, must[string](t)(root.GetString(nText)), "again")
}

// A listener fired by a batch uses the same batch.
func TestBatchReentrancy(t *testing.T) {
	noLeak(t)
	var s Scope
	defer s.Close()
	body := s.Own(must[Ref](t)(Document.Get(nBody)))
	btn, out := element(t, &s, "button"), element(t, &s, "p")
	ok(t, body.Call(nAppend, btn.Arg()))
	ok(t, btn.Call(N("focus")))
	var b Batch
	fired := 0
	ok(t, s.Listen(btn, N("blur"), 0, func(Ref) {
		fired++
		_ = make([]byte, 8<<20) // moves the memory
		b.Text(out, "inner")
		ok(t, b.Flush())
	}))
	b.Remove(btn)
	b.Attr(out, nTitle, "outer")
	ok(t, b.Flush())
	eq(t, must[string](t)(out.GetString(nTitle)), "outer")
	if fired > 0 {
		eq(t, must[string](t)(out.GetString(nText)), "inner")
	} else {
		t.Log("the browser did not fire blur on removal")
	}
}

func BenchmarkGetInt(b *testing.B) {
	n := N("nodeType")
	for i := 0; i < b.N; i++ {
		Document.GetInt(n)
	}
}

func BenchmarkSetText(b *testing.B) {
	d, _ := Document.CallRef(nCreate, String("div"))
	defer d.Release()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d.SetString(nText, "hello")
	}
}
