//go:build js && wasm

package websocket

import (
	"errors"
	"io"
	"strconv"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
)

// Message is a message received.
type Message struct {
	Text   string
	Data   []byte // instead of Text, if Binary
	Binary bool
}

// Closed is the error of a connection closed for another reason than its end.
type Closed struct {
	Code   int
	Reason string
}

func (c *Closed) Error() string {
	return "websocket: closed with code " + strconv.Itoa(c.Code) + " " + c.Reason
}

// Conn is a connection.
type Conn struct {
	// WebSocket gives access to the other methods.
	WebSocket dom.WebSocket

	scope    core.Scope
	messages []Message
	err      error         // set once closed
	wake     chan struct{} // something arrived
}

// Dial connects to a server. The address may be relative to the page.
func Dial(url string, protocols ...string) (*Conn, error) {
	args := make([]core.Arg, len(protocols))
	for i, p := range protocols {
		args[i] = core.String(p)
	}
	ws, err := dom.NewWebSocket(url, core.Array(args...))
	if err != nil {
		return nil, err
	}
	c := &Conn{WebSocket: ws, wake: make(chan struct{}, 1)}
	c.scope.Own(ws.Ref)
	ws.SetBinaryType(dom.BinaryTypeArraybuffer)
	opened := make(chan struct{}, 1)
	c.scope.Defer(ws.OnOpen(func(dom.Event) { opened <- struct{}{} }).Stop)
	c.scope.Defer(ws.OnMessage(c.receive).Stop)
	c.scope.Defer(ws.OnClose(func(e dom.CloseEvent) {
		c.end(&Closed{e.Code(), e.Reason()})
	}).Stop)
	select {
	case <-opened:
		return c, nil
	case <-c.wake:
		// The browser does not tell why, for security.
		c.scope.Close()
		return nil, errors.New("websocket: cannot connect to " + url)
	}
}

func (c *Conn) notify() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Conn) receive(e dom.MessageEvent) {
	var m Message
	data := e.Data()
	text, err := data.Text()
	if m.Text = text; err != nil {
		m.Binary = true
		m.Data, _ = data.Bytes()
	}
	c.messages = append(c.messages, m)
	c.notify()
}

func (c *Conn) end(err *Closed) {
	if c.err == nil {
		c.err = err
		if err.Code == 1000 || err.Code == 1001 {
			c.err = io.EOF
		}
	}
	c.notify()
}

// Read waits for the next message. Once the connection is closed and all the
// messages are read, the error is io.EOF, or a *Closed for an abnormal end.
func (c *Conn) Read() (Message, error) {
	for {
		if len(c.messages) > 0 {
			m := c.messages[0]
			c.messages = c.messages[1:]
			return m, nil
		}
		if c.err != nil {
			c.notify() // for another goroutine
			return Message{}, c.err
		}
		<-c.wake
	}
}

// Write sends a text. It does not wait: see WebSocket.BufferedAmount.
func (c *Conn) Write(text string) error { return c.send(core.String(text)) }

// WriteBytes sends a binary message.
func (c *Conn) WriteBytes(data []byte) error { return c.send(core.Bytes(data)) }

func (c *Conn) send(data core.Arg) error {
	if c.err != nil {
		return c.err
	}
	return c.WebSocket.Send(data)
}

// Close ends the connection.
func (c *Conn) Close() error { return c.CloseWith(1000, "") }

// CloseWith ends the connection with a code, 1000 or between 3000 and 4999, and
// a reason.
func (c *Conn) CloseWith(code int, reason string) error {
	if c.WebSocket.Ref.IsNull() {
		return nil
	}
	var err error
	if c.err == nil {
		err = c.WebSocket.CloseWith(code, reason)
	}
	c.scope.Close()
	c.WebSocket = dom.WebSocket{}
	c.end(&Closed{Code: 1000})
	return err
}
