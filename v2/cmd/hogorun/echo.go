package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
)

// echo is a minimal WebSocket server for the tests: it sends back the messages,
// which must be short. "close" makes it close the connection.
func echo(w http.ResponseWriter, r *http.Request) {
	hash := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	conn, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(hash[:]) + "\r\n\r\n")
	rw.Flush()
	for {
		opcode, data, err := readFrame(rw.Reader)
		if err != nil {
			return
		}
		opcode &= 0x0f
		if opcode == 1 && string(data) == "close" {
			opcode, data = 8, append([]byte{0x0f, 0xa0}, "bye"...) // 4000
		}
		size := []byte{byte(len(data))}
		if len(data) > 125 {
			size = binary.BigEndian.AppendUint16([]byte{126}, uint16(len(data)))
		}
		rw.Write(append(append([]byte{0x80 | opcode}, size...), data...))
		rw.Flush()
		if opcode == 8 {
			return
		}
	}
}

// maxFrame limits what a page may send in one frame.
const maxFrame = 64 << 20

// readFrame reads a frame sent by the browser (masked). The opcode keeps the
// FIN bit (0x80).
func readFrame(r *bufio.Reader) (opcode byte, data []byte, err error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return 0, nil, err
	}
	size := uint64(head[1] & 0x7f)
	switch size {
	case 126:
		long := make([]byte, 2)
		if _, err := io.ReadFull(r, long); err != nil {
			return 0, nil, err
		}
		size = uint64(binary.BigEndian.Uint16(long))
	case 127:
		long := make([]byte, 8)
		if _, err := io.ReadFull(r, long); err != nil {
			return 0, nil, err
		}
		size = binary.BigEndian.Uint64(long)
	}
	if size > maxFrame {
		return 0, nil, errors.New("hogorun: websocket frame too big")
	}
	mask := make([]byte, 4)
	if _, err := io.ReadFull(r, mask); err != nil {
		return 0, nil, err
	}
	data = make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	for i := range data {
		data[i] ^= mask[i%4]
	}
	// the FIN bit is kept: the messages in several frames are put together by readMessage
	return head[0] & 0x8f, data, nil
}
