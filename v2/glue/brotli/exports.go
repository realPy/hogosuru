//go:build tinygo

package main

import "unsafe"

// The functions of hogosuru-brotli.wasm. An instance decodes one stream:
//
//	for each piece: p = input(n), copy the piece at p, push(n), then
//	    n = read() while n > 0: n bytes are at output(), copy them
//	at the end: finish(), then read() as above
//
// A negative number is an error: message() and message_length() give its
// text. The buffers grow with the pieces given, and the ring buffer of the
// decoder with the window of the stream.

var (
	dec *decoder
	in  []byte
	out []byte
	msg []byte
)

const outSize = 64 << 10

func get() *decoder {
	if dec == nil {
		dec = newDecoder()
		out = make([]byte, outSize)
	}
	return dec
}

func addr(b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	return uint32(uintptr(unsafe.Pointer(&b[0])))
}

func fail(err error) int32 {
	msg = []byte(err.Error())
	return code(err)
}

// input returns where to put the next piece, of n bytes.
//
//go:wasmexport input
func input(n uint32) uint32 {
	get()
	if uint32(cap(in)) < n {
		in = make([]byte, n)
	}
	return addr(in[:cap(in)])
}

// push gives the n bytes put at input.
//
//go:wasmexport push
func push(n uint32) int32 {
	if n > uint32(cap(in)) {
		n = uint32(cap(in))
	}
	if err := get().push(in[:n]); err != nil {
		return fail(err)
	}
	return 0
}

// finish tells that the stream has no more pieces.
//
//go:wasmexport finish
func finish() { get().close() }

// read decodes up to 64 KiB, put at output, and returns their number: 0 when
// it needs the next piece, or is done after finish.
//
//go:wasmexport read
func read() int32 {
	n, err := get().read(out)
	if err != nil {
		return fail(err)
	}
	return int32(n)
}

//go:wasmexport output
func output() uint32 { get(); return addr(out) }

//go:wasmexport message
func message() uint32 { return addr(msg) }

//go:wasmexport message_length
func messageLength() uint32 { return uint32(len(msg)) }

func main() {}
