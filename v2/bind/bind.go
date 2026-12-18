//go:build js && wasm

package bind

import (
	"errors"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
)

// Binder is a struct with a generated method.
type Binder interface {
	Bind(s *core.Scope, root dom.Parent) error
}

// The functions below are called by the generated code.

func fail(field, message string) error { return errors.New("bind: field " + field + ": " + message) }

// One returns the first element matching selector.
func One[T any, P dom.Wrapper[T]](s *core.Scope, root dom.Parent, field, selector string, optional bool) (T, error) {
	var zero T
	e, err := root.QuerySelector(selector)
	if err != nil {
		return zero, fail(field, err.Error())
	}
	if e.IsNull() {
		if optional {
			return zero, nil
		}
		return zero, fail(field, "no element matches "+selector)
	}
	s.Own(e.Ref)
	return as[T, P](e, field, selector)
}

func as[T any, P dom.Wrapper[T]](e dom.Element, field, selector string) (T, error) {
	v, ok := dom.As[T, P](e)
	if !ok {
		return v, fail(field, selector+" matches a <"+e.LocalName()+">, which is not of the type of the field")
	}
	return v, nil
}

// All returns all the elements matching selector.
func All[T any, P dom.Wrapper[T]](s *core.Scope, root dom.Parent, field, selector string) ([]T, error) {
	list, err := root.QuerySelectorAll(selector)
	if err != nil {
		return nil, fail(field, err.Error())
	}
	defer list.Release()
	out := make([]T, 0, list.Length())
	for i := range list.Length() {
		n, err := list.Item(i)
		if err != nil {
			return nil, fail(field, err.Error())
		}
		s.Own(n.Ref)
		v, err := as[T, P](dom.Wrap[dom.Element](n.Ref), field, selector)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func effect(s *core.Scope, f func() error) {
	s.Defer(signal.Effect(func() {
		if err := f(); err != nil {
			panic("bind: " + err.Error())
		}
	}).Stop)
}

// Text displays get as the text of e.
func Text(s *core.Scope, e dom.Element, get func() string) {
	effect(s, func() error { return e.SetTextContent(get()) })
}

// Attr displays get as an attribute of e.
func Attr(s *core.Scope, e dom.Element, name string, get func() string) {
	effect(s, func() error { return e.SetAttribute(name, get()) })
}

// Flag adds or removes an attribute of e.
func Flag(s *core.Scope, e dom.Element, name string, get func() bool) {
	effect(s, func() error { _, err := e.ToggleAttribute(name, get()); return err })
}

// Prop displays get as a property of e.
func Prop(s *core.Scope, e dom.Element, name string, get func() core.Arg) {
	n := core.N(name)
	effect(s, func() error { return e.Ref.Set(n, get()) })
}

// Value links v to the value of a field.
func Value(s *core.Scope, e dom.Element, v *signal.Signal[string]) {
	in := dom.Wrap[dom.HTMLInputElement](e.Ref) // or any element having a value
	effect(s, func() error {
		// Writing the same value would move the cursor.
		if value := v.Get(); value != in.Value() {
			return in.SetValue(value)
		}
		return nil
	})
	s.Defer(e.OnInput(func(dom.InputEvent) { v.Set(in.Value()) }).Stop)
}

// Checked links v to a check box.
func Checked(s *core.Scope, e dom.Element, v *signal.Signal[bool]) {
	in := dom.Wrap[dom.HTMLInputElement](e.Ref)
	effect(s, func() error { return in.SetChecked(v.Get()) })
	s.Defer(e.OnChange(func(dom.Event) { v.Set(in.Checked()) }).Stop)
}
