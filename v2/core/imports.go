//go:build js && wasm

package core

import (
	// The runtime crashes on resume if syscall/js is not linked, even though
	// nothing here uses it.
	_ "syscall/js"
	"unsafe"
)

// All pointers are only read during the call, hence noescape.

//go:wasmimport hogosuru setup
func jsSetup(status unsafe.Pointer)

//go:wasmimport hogosuru name
//go:noescape
func jsName(id uint32, s string)

//go:wasmimport hogosuru release
func jsRelease(r uint32)

//go:wasmimport hogosuru dup
func jsDup(out, r uint32) uint32

//go:wasmimport hogosuru get_ref
func jsGetRef(out, r, name uint32) uint32

//go:wasmimport hogosuru get_owned
func jsGetOwned(out, r, name, prev uint32) uint32

//go:wasmimport hogosuru is_a
func jsIsA(r, name uint32) uint32

//go:wasmimport hogosuru get_num
func jsGetNum(r, name, isBool uint32) float64

//go:wasmimport hogosuru get_str
//go:noescape
func jsGetStr(r, name uint32, buf unsafe.Pointer, size uint32) int32

//go:wasmimport hogosuru at
func jsAt(out, r, i uint32) uint32

//go:wasmimport hogosuru set
//go:noescape
func jsSet(r, name uint32, arg unsafe.Pointer)

//go:wasmimport hogosuru set_str
//go:noescape
func jsSetStr(r, name uint32, s string)

//go:wasmimport hogosuru call
//go:noescape
func jsCall(r, name uint32, args unsafe.Pointer, n uint32)

//go:wasmimport hogosuru call_ref
//go:noescape
func jsCallRef(out, r, name uint32, args unsafe.Pointer, n uint32) uint32

//go:wasmimport hogosuru call_num
//go:noescape
func jsCallNum(r, name uint32, args unsafe.Pointer, n, isBool uint32) float64

//go:wasmimport hogosuru call_str
//go:noescape
func jsCallStr(r, name uint32, args unsafe.Pointer, n uint32, buf unsafe.Pointer, size uint32) int32

//go:wasmimport hogosuru construct
//go:noescape
func jsConstruct(out, ctor uint32, args unsafe.Pointer, n uint32) uint32

//go:wasmimport hogosuru instance_of
func jsInstanceOf(r, ctor uint32) uint32

//go:wasmimport hogosuru take
//go:noescape
func jsTake(dst unsafe.Pointer)

//go:wasmimport hogosuru bytes
func jsBytes(r uint32) uint32

//go:wasmimport hogosuru set_err
func jsSetErr(r uint32)

//go:wasmimport hogosuru err_str
//go:noescape
func jsErrStr(message uint32, buf unsafe.Pointer, size uint32) int32

//go:wasmimport hogosuru listen
func jsListen(r, name, cb, flags uint32)

//go:wasmimport hogosuru func
func jsFunc(out, cb uint32)

//go:wasmimport hogosuru result
//go:noescape
func jsResult(arg unsafe.Pointer)

//go:wasmimport hogosuru define
//go:noescape
func jsDefine(name string, attrs unsafe.Pointer, cb uint32)

//go:wasmimport hogosuru then
func jsThen(r, cb uint32)

//go:wasmimport hogosuru unlisten
func jsUnlisten(cb uint32)

//go:wasmimport hogosuru arg
func jsArg(out, token uint32) uint32

//go:wasmimport hogosuru template
//go:noescape
func jsTemplate(out uint32, html string) uint32

//go:wasmimport hogosuru flush
//go:noescape
func jsFlush(ops unsafe.Pointer, nops uint32, text unsafe.Pointer, ntext uint32)
