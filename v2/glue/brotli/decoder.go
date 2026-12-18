// Command brotli is hogosuru-brotli.wasm: a brotli decoder for the browsers
// that cannot decompress brotli themselves. hogosuru.js gives it the
// compressed data in pieces, as they arrive, and takes the output as it is
// produced. It is built by build.sh with TinyGo, as a wasm module that imports
// nothing; exports.go lists its functions.
package main

import (
	"errors"
	"io"

	"github.com/andybalholm/brotli"
)

// decoder decompresses a stream given in pieces, without a goroutine.
//
// brotli.Reader pulls its input, but it is a loop around a decoder that is
// pushed: when the decoder needs more input, the Reader has consumed all of
// it and asks its source. If the source has nothing yet, it gives 0 bytes and
// no error, and the Reader returns 0, nil with its state intact: the next
// Read, once a piece is pushed, carries on. So decoder is the source of its
// Reader: push sets the piece, read decodes until it is used up.
type decoder struct {
	r       *brotli.Reader
	pending []byte // the piece pushed, not yet given to r
	end     bool   // no piece will come
	done    bool   // the stream is complete
	err     error
}

func newDecoder() *decoder {
	d := new(decoder)
	d.r = brotli.NewReader(d)
	return d
}

// Read gives the piece pushed to the Reader.
func (d *decoder) Read(p []byte) (int, error) {
	if len(d.pending) == 0 {
		if d.end {
			return 0, io.EOF
		}
		return 0, nil
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}

var errOrder = errors.New("a piece was pushed before the previous one was decoded")

// push gives the next piece. read must have used up the previous one: it
// returned 0. b must not change until then.
func (d *decoder) push(b []byte) error {
	if d.err == nil && (len(d.pending) > 0 || d.end) {
		d.err = errOrder
	}
	if d.err == nil {
		d.pending = b
	}
	return d.err
}

// close tells that no piece will come. read then finishes the stream, or
// fails if it is incomplete.
func (d *decoder) close() { d.end = true }

// read decodes the next bytes into p. It returns 0 and no error once the piece
// pushed is used up, or after close, once the stream is complete.
func (d *decoder) read(p []byte) (int, error) {
	if d.err != nil {
		return 0, d.err
	}
	if d.done {
		// Bytes after the end of the stream.
		if len(d.pending) > 0 {
			d.err = errTrailing
		}
		return 0, d.err
	}
	n, err := d.r.Read(p)
	if err == io.EOF {
		d.done, err = true, nil
	}
	if err != nil {
		d.err = describe(err)
		if n > 0 {
			return n, nil // the error comes at the next read
		}
		return 0, d.err
	}
	if d.done && len(d.pending) > 0 {
		d.err = errTrailing
	}
	return n, nil
}

// The errors, by kind: the code that read returns to JS.
var (
	errTruncated = errors.New("the data ends before the end of the stream: it is truncated")
	errTrailing  = errors.New("the data goes on after the end of the stream")
)

type corrupt struct{ err error }

func (c corrupt) Error() string { return "the data is not valid brotli (" + c.err.Error() + ")" }

func describe(err error) error {
	switch {
	case err == io.ErrUnexpectedEOF:
		return errTruncated
	case err.Error() == "brotli: excessive input":
		return errTrailing
	}
	return corrupt{err}
}

// code is the number read gives to JS for err: always negative.
func code(err error) int32 {
	switch err {
	case errTruncated:
		return -2
	case errTrailing:
		return -3
	case errOrder:
		return -4
	}
	return -1
}
