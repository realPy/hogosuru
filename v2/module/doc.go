// Package module starts other programs in the same page, to load a part of an
// application only when it is needed.
//
//	err := module.Load("editor.wasm")
//
// Each program has its own memory and its own signals; they communicate through
// the page, for example with events. They must be built with the same compiler,
// Go or TinyGo, as they share wasm_exec.js.
package module
