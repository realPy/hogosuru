//go:build js && wasm

package webcrypto_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	. "github.com/realPy/hogosuru/v2/webcrypto"
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func eq(t *testing.T, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("got  %x\nwant %x", got, want)
	}
}

func noLeak(t *testing.T) {
	Available() // keeps the API
	var b [1]byte
	Random(b[:])
	refs := core.LiveRefs()
	t.Cleanup(func() {
		if n := core.LiveRefs(); n != refs {
			t.Errorf("refs: %d -> %d", refs, n)
		}
	})
}

func TestRandomAndDigest(t *testing.T) {
	noLeak(t)
	if !Available() {
		t.Fatal("not available")
	}
	a, b := make([]byte, 100000), make([]byte, 100000)
	if err := Random(a); err != nil {
		t.Fatal(err)
	}
	if err := Random(b); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a[70000:], b[70000:]) || bytes.Equal(a[99900:], make([]byte, 100)) {
		t.Fatal("not random")
	}
	for _, data := range [][]byte{nil, []byte("abc"), a} {
		s2, s5 := sha256.Sum256(data), sha512.Sum512(data)
		eq(t, must[[]byte](t)(Digest(SHA256, data)), s2[:])
		eq(t, must[[]byte](t)(Digest(SHA512, data)), s5[:])
	}
	if _, err := Digest("MD5", nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestHMACAndAES(t *testing.T) {
	noLeak(t)
	secret, msg := []byte("secret"), []byte("héllo")
	alg := HMAC(SHA256)
	k := must[Key](t)(Import(alg, Raw, secret, false, Sign, Verify))
	defer k.Release()
	mac := hmac.New(sha256.New, secret)
	mac.Write(msg)
	sig := must[[]byte](t)(k.Sign(alg, msg))
	eq(t, sig, mac.Sum(nil))
	if !must[bool](t)(k.Verify(alg, sig, msg)) || must[bool](t)(k.Verify(alg, sig[1:], msg)) {
		t.Fatal("verify")
	}
	if _, err := k.Export(Raw); err == nil {
		t.Fatal("not extractable")
	}

	// What the browser encrypts, Go decrypts.
	nonce := make([]byte, 12)
	Random(nonce)
	gcm := AESGCM(nonce, []byte("more"))
	for _, bits := range []int{128, 256} {
		k := must[Key](t)(Generate(gcm.Bits(bits), true, Encrypt, Decrypt))
		raw := must[[]byte](t)(k.Export(Raw))
		if len(raw)*8 != bits {
			t.Fatalf("%d bits, want %d", len(raw)*8, bits)
		}
		block, _ := aes.NewCipher(raw)
		std, _ := cipher.NewGCM(block)
		out := must[[]byte](t)(k.Encrypt(gcm, msg))
		eq(t, must[[]byte](t)(std.Open(nil, nonce, out, []byte("more"))), msg)
		eq(t, must[[]byte](t)(k.Decrypt(gcm, out)), msg)
		out[0] ^= 1
		if _, err := k.Decrypt(gcm, out); err == nil {
			t.Fatal("a change was not detected")
		}
		k.Release()
	}
	for _, alg := range []Algorithm{AESCBC(make([]byte, 16)), AESCTR(make([]byte, 16), 64)} {
		k := must[Key](t)(Generate(alg, false, Encrypt, Decrypt))
		eq(t, must[[]byte](t)(k.Decrypt(alg, must[[]byte](t)(k.Encrypt(alg, msg)))), msg)
		k.Release()
	}
}

func TestPairs(t *testing.T) {
	noLeak(t)
	msg := []byte("message")
	for name, alg := range map[string]Algorithm{
		"RS256": RSAPKCS1v15(SHA256), "PS256": RSAPSS(SHA256, 32),
		"ES256": ECDSA(P256, SHA256), "ES384": ECDSA(P384, SHA384), "EdDSA": Ed25519(),
	} {
		private, public, err := GeneratePair(alg, true, Sign, Verify)
		if err != nil {
			t.Fatal(name, err)
		}
		sig := must[[]byte](t)(private.Sign(alg, msg))
		again := must[Key](t)(Import(alg, SPKI, must[[]byte](t)(public.Export(SPKI)), false, Verify))
		if !must[bool](t)(again.Verify(alg, sig, msg)) || must[bool](t)(again.Verify(alg, sig, msg[1:])) {
			t.Errorf("%s: verify", name)
		}
		copied := must[Key](t)(Import(alg, PKCS8, must[[]byte](t)(private.Export(PKCS8)), false, Sign))
		if !must[bool](t)(public.Verify(alg, must[[]byte](t)(copied.Sign(alg, msg)), msg)) {
			t.Errorf("%s: copied key", name)
		}
		for _, k := range []Key{private, public, again, copied} {
			k.Release()
		}
	}

	oaep := RSAOAEP(SHA256, []byte("label"))
	private, public, err := GeneratePair(oaep, false, Encrypt, Decrypt)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, must[[]byte](t)(private.Decrypt(oaep, must[[]byte](t)(public.Encrypt(oaep, msg)))), msg)
	private.Release()
	public.Release()
}

func TestDerive(t *testing.T) {
	noLeak(t)
	secret, salt, info := []byte("a secret"), []byte("salt"), []byte("info")
	for _, v := range []struct {
		alg  Algorithm
		want []byte
	}{
		{PBKDF2(SHA256, salt, 1000), must[[]byte](t)(pbkdf2.Key(sha256.New, string(secret), salt, 1000, 40))},
		{HKDF(SHA256, salt, info), must[[]byte](t)(hkdf.Key(sha256.New, secret, salt, string(info), 40))},
	} {
		k := must[Key](t)(Import(v.alg, Raw, secret, false, Derive))
		eq(t, must[[]byte](t)(k.DeriveBits(v.alg, 320)), v.want)
		k.Release()
	}

	for _, alg := range []func(Key) Algorithm{func(k Key) Algorithm { return ECDH(P256, k) }, X25519} {
		a, pa, err := GeneratePair(alg(Key{}), false, Derive)
		if err != nil {
			t.Fatal(err)
		}
		b, pb, err := GeneratePair(alg(Key{}), false, Derive)
		if err != nil {
			t.Fatal(err)
		}
		eq(t, must[[]byte](t)(a.DeriveBits(alg(pb), 256)), must[[]byte](t)(b.DeriveBits(alg(pa), 256)))
		for _, k := range []Key{a, pa, b, pb} {
			k.Release()
		}
	}
}
