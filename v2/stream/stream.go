//go:build js && wasm

package stream

import (
	"errors"
	"io"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
)

var (
	nBody    = core.N("body")
	nRead    = core.N("read")
	nValue   = core.N("value")
	nDone    = core.N("done")
	nPull    = core.N("pull")
	nCancel  = core.N("cancel")
	nEnqueue = core.N("enqueue")
	nClose   = core.N("close")
	nHWM     = core.N("highWaterMark")
)

// Body returns the body of a Response, a Request or a Blob.
func Body(r core.Ref) (dom.ReadableStream, error) {
	s, err := r.Get(nBody)
	if err == nil && s.IsNull() {
		err = errors.New("stream: no body")
	}
	return dom.Wrap[dom.ReadableStream](s), err
}

type reader struct {
	stream dom.ReadableStream
	reader dom.ReadableStreamDefaultReader
	rest   []byte
	err    error
}

// NewReader reads a stream of bytes. It owns the stream, freed by Close.
func NewReader(s dom.ReadableStream) (io.ReadCloser, error) {
	r, err := dom.NewReadableStreamDefaultReader(s)
	if err != nil {
		return nil, err
	}
	return &reader{stream: s, reader: r}, nil
}

func (r *reader) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	for len(r.rest) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		r.rest, r.err = r.next()
	}
	n := copy(b, r.rest)
	r.rest = r.rest[n:]
	return n, nil
}

func (r *reader) next() ([]byte, error) {
	p, err := r.reader.Ref.CallRef(nRead)
	if err != nil {
		return nil, err
	}
	result, err := p.Await()
	p.Release()
	if err != nil {
		return nil, err
	}
	defer result.Release()
	done, err := result.GetBool(nDone)
	if err != nil {
		return nil, err
	}
	if done {
		return nil, io.EOF
	}
	v, err := result.GetOwned(nValue)
	if err != nil {
		return nil, err
	}
	if text, err := v.Text(); err == nil {
		return []byte(text), nil
	}
	return v.Bytes()
}

// Close stops reading, and frees the stream.
func (r *reader) Close() error {
	if r.err == errClosed {
		return nil
	}
	r.err, r.rest = errClosed, nil
	p, err := r.reader.Cancel()
	if err == nil {
		// A failed stream fails again: the error was given by Read.
		err = p.Ref.Then(func(core.Ref, error) {})
		p.Release()
	}
	r.reader.Release()
	r.stream.Release()
	return err
}

var errClosed = errors.New("stream: already closed")

type writer struct {
	stream dom.WritableStream
	writer dom.WritableStreamDefaultWriter
	closed bool
}

// NewWriter writes to a stream of bytes. It owns the stream, freed by Close,
// which also waits for everything to be written.
func NewWriter(s dom.WritableStream) (io.WriteCloser, error) {
	w, err := s.GetWriter()
	if err != nil {
		return nil, err
	}
	return &writer{stream: s, writer: w}, nil
}

func (w *writer) Write(b []byte) (int, error) {
	if w.closed {
		return 0, errClosed
	}
	p, err := w.writer.Write(core.Bytes(b))
	if err == nil {
		_, err = p.Await()
	}
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

func (w *writer) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	p, err := w.writer.Close()
	if err == nil {
		_, err = p.Await()
	}
	w.writer.Release()
	w.stream.Release()
	return err
}

// FromReader returns a stream giving the content of r, for example for the body
// of a request. r is closed at the end if it is an io.Closer. The stream must
// be released only once it has been read.
func FromReader(r io.Reader) (dom.ReadableStream, error) {
	end := func() {
		if c, ok := r.(io.Closer); ok {
			c.Close()
		}
	}
	buf := make([]byte, 64<<10)
	var pull, cancel core.Func
	pull = core.NewCallback(func(args []core.Ref) core.Arg {
		controller, err := args[0].Dup()
		if err != nil {
			return core.Arg{}
		}
		p, err := core.NewPromise(func(s *core.Scope) (core.Arg, error) {
			s.Own(controller)
			n, err := r.Read(buf)
			for n == 0 && err == nil {
				n, err = r.Read(buf)
			}
			if n > 0 {
				if err := controller.Call(nEnqueue, core.Bytes(buf[:n])); err != nil {
					return core.Arg{}, err
				}
			}
			if err == io.EOF {
				end()
				return core.Arg{}, controller.Call(nClose)
			}
			return core.Arg{}, err
		})
		if err != nil {
			return core.Arg{}
		}
		// The promise must outlive this call, which returns it.
		go p.Release()
		return p.Arg()
	})
	cancel = core.NewCallback(func([]core.Ref) core.Arg { end(); return core.Arg{} })
	var source, strategy core.Fields
	source.Add(nPull, pull.Ref.Arg())
	source.Add(nCancel, cancel.Ref.Arg())
	strategy.Add(nHWM, core.Int(0)) // read when asked
	ctor, err := core.Global.GetOwned(nReadableStream)
	if err != nil {
		return dom.ReadableStream{}, err
	}
	s, err := ctor.New(source.Arg(), strategy.Arg())
	if err != nil {
		return dom.ReadableStream{}, err
	}
	s.OnRelease(func() { pull.Release(); cancel.Release() })
	return dom.Wrap[dom.ReadableStream](s), nil
}

var nReadableStream = core.N("ReadableStream")

// Compress returns the compressed content of s, of which it takes the ownership.
func Compress(s dom.ReadableStream, f dom.CompressionFormat) (dom.ReadableStream, error) {
	c, err := dom.NewCompressionStream(f)
	if err != nil {
		return dom.ReadableStream{}, err
	}
	defer c.Release()
	return pipe(s, c.Readable(), c.Writable())
}

// Decompress returns the original content of s, of which it takes the ownership.
func Decompress(s dom.ReadableStream, f dom.CompressionFormat) (dom.ReadableStream, error) {
	c, err := dom.NewDecompressionStream(f)
	if err != nil {
		return dom.ReadableStream{}, err
	}
	defer c.Release()
	return pipe(s, c.Readable(), c.Writable())
}

func pipe(s dom.ReadableStream, r dom.ReadableStream, w dom.WritableStream) (dom.ReadableStream, error) {
	out, err := s.PipeThrough(dom.ReadableWritablePair{Readable: r, Writable: w})
	if err != nil {
		return out, err
	}
	out.Ref.OnRelease(s.Release)
	return out, nil
}
