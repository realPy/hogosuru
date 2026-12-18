// The decoder, tested by Go on the computer: in the browser, the tests of
// browser_test.go run the one built by TinyGo.

//go:build !js

package main

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"testing"

	"github.com/andybalholm/brotli"
)

// decode gives z to a decoder in pieces of random sizes, reading with an
// output buffer of out bytes, as hogosuru.js does.
func decode(z []byte, seed uint64, maxPiece, out int) ([]byte, error) {
	r := rand.New(rand.NewPCG(seed, 2))
	d := newDecoder()
	buf := make([]byte, out)
	var got []byte
	drain := func() error {
		for {
			n, err := d.read(buf)
			if err != nil {
				return err
			}
			if n == 0 {
				return nil
			}
			got = append(got, buf[:n]...)
		}
	}
	for len(z) > 0 {
		n := min(1+r.IntN(maxPiece), len(z))
		// The piece is a copy, overwritten once used, as the input buffer is.
		piece := append([]byte(nil), z[:n]...)
		z = z[n:]
		if err := d.push(piece); err != nil {
			return got, err
		}
		if err := drain(); err != nil {
			return got, err
		}
		for i := range piece {
			piece[i] = 0xAA
		}
	}
	d.close()
	return got, drain()
}

func TestDecode(t *testing.T) {
	for _, c := range []struct {
		name           string
		size           int
		quality, lgwin int
		maxPiece, out  int
	}{
		{"empty", 0, 11, 22, 10, 100},
		{"small", 1000, 11, 22, 1, 1},
		{"q5", 3 << 20, 5, 22, 70000, 64 << 10},
		{"q11 small pieces", 1 << 20, 11, 24, 300, 1000},
		{"q11 large window", 3 << 20, 11, 24, 1 << 20, 64 << 10},
		{"q1", 2 << 20, 1, 16, 5000, 7},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := sample(c.size, uint64(c.size))
			z := compress(t, data, c.quality, c.lgwin)
			got, err := decode(z, 1, c.maxPiece, c.out)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, data) {
				t.Fatalf("got %d bytes, want %d, different", len(got), len(data))
			}
		})
	}
}

func TestErrors(t *testing.T) {
	data := sample(200000, 3)
	z := compress(t, data, 9, 22)
	for _, cut := range []int{0, 1, 10, len(z) / 2, len(z) - 1} {
		if _, err := decode(z[:cut], 4, 1000, 4096); err != errTruncated {
			t.Errorf("cut at %d: %v, want %v", cut, err, errTruncated)
		}
	}
	if _, err := decode(append(z, 0, 1, 2), 5, 1000, 4096); err != errTrailing {
		t.Errorf("trailing bytes: %v, want %v", err, errTrailing)
	}
	// An uncompressed program is not brotli.
	_, err := decode([]byte("\x00asm\x01\x00\x00\x00 and some more bytes"), 6, 3, 4096)
	var c corrupt
	if !errors.As(err, &c) || code(err) != -1 {
		t.Errorf("not brotli: %v (%d)", err, code(err))
	}
	bad := append([]byte(nil), z...)
	for i := 100; i < len(bad); i += 97 {
		bad[i] ^= 0xFF
	}
	if _, err := decode(bad, 7, 1000, 4096); !errors.As(err, &c) {
		t.Errorf("corrupt: %v", err)
	}
	// The error stays.
	d := newDecoder()
	d.push([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	_, err1 := d.read(make([]byte, 10))
	_, err2 := d.read(make([]byte, 10))
	if err1 == nil || err2 != err1 {
		t.Errorf("errors %v then %v", err1, err2)
	}
	if d.push([]byte{1}) != err1 {
		t.Error("push after an error")
	}
	d = newDecoder()
	d.push([]byte{1, 2})
	if d.push([]byte{3}) != errOrder || code(errOrder) != -4 {
		t.Error("push before the previous piece is decoded")
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(compress(f, sample(5000, 8), 11, 22), uint64(1))
	f.Add([]byte{0x0b, 0x02, 0x80, 0x68, 0x69, 0x03}, uint64(2))
	f.Fuzz(func(t *testing.T, z []byte, seed uint64) {
		want := bytes.NewBuffer(nil)
		// A few bytes may expand to gigabytes: skip those.
		n, errWant := want.ReadFrom(io.LimitReader(brotli.NewReader(bytes.NewReader(z)), 1<<20))
		if n == 1<<20 {
			t.Skip()
		}
		got, err := decode(z, seed, 64, 33)
		if (err == nil) != (errWant == nil) {
			t.Fatalf("decoder: %v, Reader: %v", err, errWant)
		}
		if err == nil && !bytes.Equal(got, want.Bytes()) {
			t.Fatal("different output")
		}
	})
}
