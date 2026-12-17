//go:build js && wasm

package core

import "unsafe"

// Ref designates a JavaScript value. The zero Ref is null.
type Ref uint32

const (
	Null     Ref = 0
	Global   Ref = 1 // globalThis
	Document Ref = 2 // undefined in a worker
)

const (
	indexBits = 22
	indexMask = 1<<indexBits - 1
	genMask   = 1<<9 - 1
	reserved  = 3 // Null, Global and Document are never released
)

var (
	live  = make([]Ref, reserved) // live Ref of each index, 0 when free
	gens  = make([]uint16, reserved)
	free  []uint32
	count int // live refs, not counting the reserved ones

	// children are the refs obtained with GetOwned, by owner.
	children = map[Ref][]child{}
)

type child struct {
	n *Name
	r Ref
	f func() // instead of r
}

func (c child) release() {
	if c.f != nil {
		c.f()
		return
	}
	c.r.Release()
}

func alloc() Ref {
	var i uint32
	if n := len(free); n > 0 {
		i = free[n-1]
		free = free[:n-1]
	} else {
		i = uint32(len(live))
		if i > indexMask {
			panic("hogosuru: too many live refs, some are probably never released")
		}
		live = append(live, 0)
		gens = append(gens, 0)
	}
	r := Ref(uint32(gens[i])<<indexBits | i)
	live[i] = r
	count++
	return r
}

// recycle makes the index of r available, and reports whether r was live.
func recycle(r Ref) bool {
	i := uint32(r) & indexMask
	if i < reserved || int(i) >= len(live) || live[i] != r {
		return false
	}
	live[i] = 0
	count--
	// An index out of generations is abandoned: an old Ref can thus never
	// designate another object.
	if gens[i] < genMask {
		gens[i]++
		free = append(free, i)
	}
	return true
}

// keep returns out if JavaScript stored a value in it, and Null otherwise.
func keep(out Ref, stored uint32) (Ref, error) {
	if stored != 0 {
		return out, nil
	}
	recycle(out)
	return Null, check()
}

// LiveRefs returns the number of refs not yet released, to track leaks.
func LiveRefs() int { return count }

// Release forgets the value, and the ones obtained from it with GetOwned.
// Releasing twice has no effect.
func (r Ref) Release() {
	if recycle(r) {
		jsRelease(uint32(r))
		for _, c := range disown(r) {
			c.release()
		}
	}
}

func disown(r Ref) []child {
	c, ok := children[r]
	if ok {
		delete(children, r)
	}
	return c
}

// GetOwned is Get, except that the result belongs to r: it is released with it.
// Reading again the same value returns the same Ref.
func (r Ref) GetOwned(n *Name) (Ref, error) {
	list := children[r]
	var prev Ref
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].n == n {
			prev = list[i].r
			break
		}
	}
	out := alloc()
	switch jsGetOwned(uint32(out), uint32(r), n.get(), uint32(prev)) {
	case 1:
		children[r] = append(list, child{n, out, nil})
		return out, nil
	case 2:
		recycle(out)
		return prev, nil
	}
	recycle(out)
	return Null, check()
}

// OnRelease calls f when r is released.
func (r Ref) OnRelease(f func()) { children[r] = append(children[r], child{f: f}) }

// AtOwned is At, except that the result belongs to r: it is released with it.
func (r Ref) AtOwned(i int) (Ref, error) {
	v, err := r.At(i)
	if v != Null {
		children[r] = append(children[r], child{nil, v, nil})
	}
	return v, err
}

// IsNull reports whether r is null or undefined.
func (r Ref) IsNull() bool { return r == Null }

// Dup returns a new Ref to the same value, with its own lifetime.
func (r Ref) Dup() (Ref, error) {
	out := alloc()
	return keep(out, jsDup(uint32(out), uint32(r)))
}

// Name is the name of a property, method, attribute, tag or event. It is sent
// to JavaScript once, on first use. Declare names as package variables: the
// linker drops the unused ones.
type Name struct {
	s  string
	id uint32
}

var names uint32

// N returns the Name s.
func N(s string) *Name { return &Name{s: s} }

func (n *Name) String() string { return n.s }

func (n *Name) get() uint32 {
	if n.id == 0 {
		names++
		n.id = names
		jsName(n.id, n.s)
	}
	return n.id
}

// Arg is an argument passed to JavaScript. The zero Arg is undefined.
type Arg struct { // the layout is known by hogosuru.js
	kind uint32
	n    uint32
	num  float64
	ptr  unsafe.Pointer
}

const (
	kindNull = iota + 1
	kindRef
	kindBool
	kindNum
	kindString
	kindBytes
	kindArray
	kindName
	kindObject
	kindFloats
)

// Arg converts r to an argument.
func (r Ref) Arg() Arg {
	if r == Null {
		return Arg{kind: kindNull}
	}
	return Arg{kind: kindRef, n: uint32(r)}
}

// Bool returns a boolean argument.
func Bool(b bool) Arg { return Arg{kind: kindBool, n: b2u(b)} }

// Int returns a number argument. Beyond 2^53 the value is rounded.
func Int(i int) Arg { return Arg{kind: kindNum, num: float64(i)} }

// Float returns a number argument.
func Float(f float64) Arg { return Arg{kind: kindNum, num: f} }

// String returns a string argument.
func String(s string) Arg {
	return Arg{kind: kindString, n: uint32(len(s)), ptr: unsafe.Pointer(unsafe.StringData(s))}
}

// Bytes returns a Uint8Array argument holding a copy of b.
func Bytes(b []byte) Arg {
	return Arg{kind: kindBytes, n: uint32(len(b)), ptr: unsafe.Pointer(unsafe.SliceData(b))}
}

// Float32s returns a Float32Array argument holding a copy of f.
func Float32s(f []float32) Arg {
	return Arg{kind: kindFloats, n: uint32(len(f)), ptr: unsafe.Pointer(unsafe.SliceData(f))}
}

// Array returns an array argument.
func Array(a ...Arg) Arg {
	return Arg{kind: kindArray, n: uint32(len(a)), ptr: unsafe.Pointer(unsafe.SliceData(a))}
}

// Fields builds an object argument.
type Fields []Arg

// Add appends a property.
func (f *Fields) Add(n *Name, v Arg) { *f = append(*f, Arg{kind: kindName, n: n.get()}, v) }

// Arg returns the object.
func (f Fields) Arg() Arg {
	return Arg{kind: kindObject, n: uint32(len(f) / 2), ptr: unsafe.Pointer(unsafe.SliceData(f))}
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func argv(a []Arg) (unsafe.Pointer, uint32) {
	return unsafe.Pointer(unsafe.SliceData(a)), uint32(len(a))
}

// Get returns the property n, Null if it is null or undefined.
func (r Ref) Get(n *Name) (Ref, error) {
	out := alloc()
	return keep(out, jsGetRef(uint32(out), uint32(r), n.get()))
}

// At returns the element i of an array or a list.
func (r Ref) At(i int) (Ref, error) {
	out := alloc()
	return keep(out, jsAt(uint32(out), uint32(r), uint32(i)))
}

// GetFloat returns the property n, which must be a number. Like for GetInt and
// GetBool, the error is ErrNull if it is null or undefined.
func (r Ref) GetFloat(n *Name) (float64, error) {
	v := jsGetNum(uint32(r), n.get(), 0)
	return v, check()
}

// GetInt returns the property n, which must be a number, truncated.
func (r Ref) GetInt(n *Name) (int, error) {
	v, err := r.GetFloat(n)
	return int(v), err
}

// GetBool returns the property n, which must be a boolean.
func (r Ref) GetBool(n *Name) (bool, error) {
	v := jsGetNum(uint32(r), n.get(), 1)
	return v != 0, check()
}

// GetString returns the property n, which must be a string. The error is
// ErrNull if it is null or undefined.
func (r Ref) GetString(n *Name) (string, error) {
	return result(jsGetStr(uint32(r), n.get(), unsafe.Pointer(&scratch), uint32(len(scratch))))
}

// Text returns the value of r itself, which must be a string.
func (r Ref) Text() (string, error) {
	return result(jsGetStr(uint32(r), 0, unsafe.Pointer(&scratch), uint32(len(scratch))))
}

// Float returns the value of r itself, which must be a number.
func (r Ref) Float() (float64, error) {
	v := jsGetNum(uint32(r), 0, 0)
	return v, check()
}

// Bool returns the value of r itself, which must be a boolean.
func (r Ref) Bool() (bool, error) {
	v := jsGetNum(uint32(r), 0, 1)
	return v != 0, check()
}

func result(n int32) (string, error) {
	if err := check(); err != nil {
		return "", err
	}
	if n < 0 {
		return "", ErrNull
	}
	return str(n), nil
}

// Set assigns the property n.
func (r Ref) Set(n *Name, v Arg) error {
	jsSet(uint32(r), n.get(), unsafe.Pointer(&v))
	return check()
}

// SetString assigns a string to the property n.
func (r Ref) SetString(n *Name, s string) error {
	jsSetStr(uint32(r), n.get(), s)
	return check()
}

// Call calls the method n and ignores its result.
func (r Ref) Call(n *Name, args ...Arg) error {
	p, c := argv(args)
	jsCall(uint32(r), n.get(), p, c)
	return check()
}

// CallRef calls the method n and returns its result.
func (r Ref) CallRef(n *Name, args ...Arg) (Ref, error) {
	p, c := argv(args)
	out := alloc()
	return keep(out, jsCallRef(uint32(out), uint32(r), n.get(), p, c))
}

// CallFloat calls the method n, which must return a number.
func (r Ref) CallFloat(n *Name, args ...Arg) (float64, error) {
	p, c := argv(args)
	v := jsCallNum(uint32(r), n.get(), p, c, 0)
	return v, check()
}

// CallBool calls the method n, which must return a boolean.
func (r Ref) CallBool(n *Name, args ...Arg) (bool, error) {
	p, c := argv(args)
	v := jsCallNum(uint32(r), n.get(), p, c, 1)
	return v != 0, check()
}

// CallString calls the method n, which must return a string. The error is
// ErrNull if it returns null or undefined.
func (r Ref) CallString(n *Name, args ...Arg) (string, error) {
	p, c := argv(args)
	return result(jsCallStr(uint32(r), n.get(), p, c, unsafe.Pointer(&scratch), uint32(len(scratch))))
}

// Invoke calls r, which must be a function.
func (r Ref) Invoke(args ...Arg) (Ref, error) {
	p, c := argv(args)
	out := alloc()
	return keep(out, jsCallRef(uint32(out), uint32(r), 0, p, c))
}

// New constructs an object from the constructor r.
func (r Ref) New(args ...Arg) (Ref, error) {
	p, c := argv(args)
	out := alloc()
	return keep(out, jsConstruct(uint32(out), uint32(r), p, c))
}

// InstanceOf reports whether r is an instance of the constructor ctor.
func (r Ref) InstanceOf(ctor Ref) (bool, error) {
	v := jsInstanceOf(uint32(r), uint32(ctor))
	return v != 0, check()
}

// IsA reports whether r is an instance of the global constructor ctor. It is
// false if the browser does not have it.
func (r Ref) IsA(ctor *Name) (bool, error) {
	v := jsIsA(uint32(r), ctor.get())
	return v != 0, check()
}

// Bytes returns a copy of an ArrayBuffer, typed array or DataView.
func (r Ref) Bytes() ([]byte, error) {
	n := jsBytes(uint32(r))
	if err := check(); err != nil || n == 0 {
		return nil, err
	}
	b := make([]byte, n)
	jsTake(unsafe.Pointer(&b[0]))
	return b, nil
}
