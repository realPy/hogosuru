//go:build js && wasm

package core

import "unsafe"

// ErrNull is returned when a string, a number or a boolean is expected and
// JavaScript gives null or undefined.
var ErrNull error = NullError{}

// NullError is the type of ErrNull. With TinyGo, IsNull(err) is lighter than
// err == ErrNull, which links 13 KB of reflection.
type NullError struct{}

func (NullError) Error() string { return "hogosuru: value is null or undefined" }

// IsNull reports whether err is ErrNull.
func IsNull(err error) bool {
	_, ok := err.(NullError)
	return ok
}

// Error is a JavaScript exception.
type Error struct {
	Name    string // such as "TypeError" or "NotFoundError"; may be empty
	Message string
}

func (e *Error) Error() string {
	if e.Name == "" {
		return e.Message
	}
	return e.Name + ": " + e.Message
}

// Err converts a JavaScript error, or any thrown value, to a Go error.
func (r Ref) Err() error {
	jsSetErr(uint32(r))
	if err := check(); err != nil {
		return err
	}
	return lastError()
}

// status is written by JavaScript when a call throws (1), or gives null instead
// of a number (2). Success thus costs a
// memory read instead of a second crossing.
var status uint32

// scratch receives the strings short enough to avoid a second crossing.
var scratch [2048]byte

func init() { jsSetup(unsafe.Pointer(&status)) }

func check() error {
	if status == 0 {
		return nil
	}
	s := status
	status = 0
	if s == 2 {
		return ErrNull
	}
	return lastError()
}

func lastError() error {
	name := str(jsErrStr(0, unsafe.Pointer(&scratch), uint32(len(scratch))))
	msg := str(jsErrStr(1, unsafe.Pointer(&scratch), uint32(len(scratch))))
	return &Error{Name: name, Message: msg}
}

// str reads the string of n bytes JavaScript has just produced.
func str(n int32) string {
	if n <= 0 {
		return ""
	}
	// hogosuru.js only keeps the text aside when it does not fit.
	if int(n) <= len(scratch) {
		return string(scratch[:n])
	}
	b := make([]byte, n)
	jsTake(unsafe.Pointer(&b[0]))
	return unsafe.String(&b[0], len(b))
}
