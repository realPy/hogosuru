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

// go generate ignores the files having a build constraint: no such line here.

//go:generate go run ../internal/domgen
