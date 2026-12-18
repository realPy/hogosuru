package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"
)

// wsHub is the WebSocket server of -ws, which stands for the one of the
// application's server: it accepts the connections of the page, answers its
// pings and closes, and prints what it sends.
type wsHub struct {
	mu    sync.Mutex
	conns map[*wsConn]bool
	log   io.Writer
}

type wsConn struct {
	mu   sync.Mutex // one frame written at a time
	conn net.Conn
	rw   *bufio.ReadWriter
}

func newHub(log io.Writer) *wsHub {
	return &wsHub{conns: map[*wsConn]bool{}, log: log}
}

func (c *wsConn) write(opcode byte, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := []byte{0x80 | opcode}
	switch n := len(data); {
	case n <= 125:
		b = append(b, byte(n))
	case n <= 0xffff:
		b = binary.BigEndian.AppendUint16(append(b, 126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 127), uint64(n))
	}
	if _, err := c.rw.Write(append(b, data...)); err != nil {
		return err
	}
	return c.rw.Flush()
}

// short returns a message cut for the terminal.
func short(b []byte) string {
	s := string(b)
	if !utf8.ValidString(s) {
		return fmt.Sprintf("(%d bytes)", len(b))
	}
	if len(s) > 200 {
		s = s[:200] + fmt.Sprintf("… (%d bytes)", len(b))
	}
	return s
}

func (h *wsHub) serve(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.Header.Get("Sec-WebSocket-Key") == "" {
		http.Error(w, "a WebSocket is expected", http.StatusBadRequest)
		return
	}
	hash := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	conn, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(hash[:]) + "\r\n\r\n")
	if rw.Flush() != nil {
		return
	}
	c := &wsConn{conn: conn, rw: rw}
	h.mu.Lock()
	h.conns[c] = true
	h.mu.Unlock()
	fmt.Fprintln(h.log, "hogorun: websocket opened", r.URL.Path)
	defer func() {
		h.mu.Lock()
		delete(h.conns, c)
		h.mu.Unlock()
		fmt.Fprintln(h.log, "hogorun: websocket closed", r.URL.Path)
	}()

	var message []byte
	for {
		opcode, data, err := readFrame(rw.Reader)
		if err != nil {
			return
		}
		fin, op := opcode&0x80 != 0, opcode&0x0f
		switch op {
		case 8: // close: answered with the same code
			c.write(8, data[:min(len(data), 2)])
			return
		case 9: // ping
			c.write(10, data)
			continue
		case 10: // pong
			continue
		case 1, 2:
			message = data
		case 0: // continuation
			message = append(message, data...)
		}
		if len(message) > maxFrame {
			return
		}
		if fin {
			fmt.Fprintln(h.log, "hogorun: websocket <", short(message))
			message = nil
		}
	}
}

// send sends a text message to every open connection, and returns how many
// received it.
func (h *wsHub) send(data []byte) int {
	h.mu.Lock()
	conns := make([]*wsConn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()
	n := 0
	for _, c := range conns {
		if c.write(1, data) == nil {
			n++
		}
	}
	return n
}

// wsJS defines hogorunWS.send(message) in the page: hogorun sends the message
// (a string, or a value sent as JSON) to every WebSocket of -ws, as the
// application's server would. The promise gives how many connections received
// it, and is rejected when none is open.
const wsJS = `globalThis.hogorunWS = {
  async send(message) {
    const body = typeof message === "string" ? message : JSON.stringify(message);
    const r = await fetch("/hogorun-ws", { method: "POST", body });
    const text = await r.text();
    if (!r.ok) throw new Error("hogorunWS: " + text.trim());
    return Number(text);
  },
};
`

// wsScript is added to the pages when -ws is given.
const wsScript = `<script src="/hogorun-ws.js"></script>`

// push answers POST /hogorun-ws, from hogorunWS.send.
func (h *wsHub) push(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, maxFrame))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n := h.send(data)
	if n == 0 {
		http.Error(w, "no websocket open", http.StatusConflict)
		return
	}
	fmt.Fprint(w, n)
}

// withScript adds the script of hogorunWS to a page: after <head>, or first.
func withScript(page []byte) []byte {
	lower := strings.ToLower(string(page))
	at := 0
	if i := strings.Index(lower, "<head"); i >= 0 {
		if j := strings.IndexByte(lower[i:], '>'); j >= 0 {
			at = i + j + 1
		}
	}
	out := append([]byte{}, page[:at]...)
	out = append(out, wsScript...)
	return append(out, page[at:]...)
}
