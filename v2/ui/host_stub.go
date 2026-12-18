//go:build !(js && wasm)

package ui

// Elsewhere than in a browser, only the routes can be tested.

// Host is a dom.Element.
type Host any

// Context is the life of a mounted component.
type Context struct{}
