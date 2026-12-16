//go:build js && wasm

// Command runtime is an empty program with the part of the standard library
// that any page reacting to events needs.
package main

import _ "syscall/js"

func main() { select {} }
