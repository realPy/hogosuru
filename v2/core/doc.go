// Package core is the low level bridge between Go and the browser.
//
// JavaScript values are designated by a Ref, a plain integer, and reached
// through dedicated wasm imports rather than syscall/js, which makes a call one
// to two orders of magnitude cheaper. The program must be started by
// hogosuru.js (see package glue).
//
// # Ownership
//
// The garbage collector knows nothing about a Ref: whoever obtains one calls
// Release, or hands it to a Scope. Using a released Ref returns an error, it
// never reaches another object. The argument of a callback is the exception: it
// is released when the callback returns, use Dup to keep it. So is a Ref obtained
// with GetOwned, released with the Ref it comes from.
//
// # Errors
//
// A JavaScript exception is returned as an *Error and never panics.
//
// # Callbacks
//
// A callback runs on JavaScript's stack and must not block: start a goroutine
// to wait for something, notably to call Await.
package core
