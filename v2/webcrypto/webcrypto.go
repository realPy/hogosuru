//go:build js && wasm

package webcrypto

import (
	"errors"

	"github.com/realPy/hogosuru/v2/core"
)

// Format is the encoding of a key.
type Format string

const (
	Raw   Format = "raw"   // the bytes of a secret, or of a public key on a curve
	SPKI  Format = "spki"  // a public key, "BEGIN PUBLIC KEY" in PEM
	PKCS8 Format = "pkcs8" // a private key, "BEGIN PRIVATE KEY" in PEM
)

// Usage is what a key may be used for.
type Usage string

const (
	Sign    Usage = "sign"
	Verify  Usage = "verify"
	Encrypt Usage = "encrypt"
	Decrypt Usage = "decrypt"
	Derive  Usage = "deriveBits"
)

var (
	nCrypto     = core.N("crypto")
	nSubtle     = core.N("subtle")
	nRandom     = core.N("getRandomValues")
	nUint8Array = core.N("Uint8Array")
	nDigest     = core.N("digest")
	nImport     = core.N("importKey")
	nExport     = core.N("exportKey")
	nGenerate   = core.N("generateKey")
	nSign       = core.N("sign")
	nVerify     = core.N("verify")
	nEncrypt    = core.N("encrypt")
	nDecrypt    = core.N("decrypt")
	nDerive     = core.N("deriveBits")
	nPrivate    = core.N("privateKey")
)

func subtle() (core.Ref, error) {
	c, err := core.Global.GetOwned(nCrypto)
	if err != nil {
		return core.Null, err
	}
	s, err := c.GetOwned(nSubtle)
	if err == nil && s.IsNull() {
		err = errors.New("webcrypto: only available on https and localhost")
	}
	return s, err
}

// Available reports whether the page may use this package.
func Available() bool {
	_, err := subtle()
	return err == nil
}

// call waits for the result of a method.
func call(method *core.Name, args ...core.Arg) (core.Ref, error) {
	s, err := subtle()
	if err != nil {
		return core.Null, err
	}
	p, err := s.CallRef(method, args...)
	if err != nil {
		return core.Null, err
	}
	defer p.Release()
	return p.Await()
}

func bytes(r core.Ref, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	defer r.Release()
	return r.Bytes()
}

// Random fills b with random bytes fit for a key. It does not wait, and works
// on any page.
func Random(b []byte) error {
	c, err := core.Global.GetOwned(nCrypto)
	if err != nil {
		return err
	}
	ctor, err := core.Global.GetOwned(nUint8Array)
	if err != nil {
		return err
	}
	for len(b) > 0 {
		n := min(len(b), 65536) // the limit of a call
		a, err := ctor.New(core.Int(n))
		if err != nil {
			return err
		}
		if err = c.Call(nRandom, a.Arg()); err == nil {
			var r []byte
			r, err = a.Bytes()
			copy(b, r)
		}
		a.Release()
		if err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}

// Digest returns the hash of data.
func Digest(h Hash, data []byte) ([]byte, error) {
	return bytes(call(nDigest, core.String(string(h)), core.Bytes(data)))
}

// Key is a key held by the browser. It must be released.
type Key struct{ Ref core.Ref }

// Release frees the key.
func (k Key) Release() { k.Ref.Release() }

func usagesArg(usages []Usage) core.Arg {
	args := make([]core.Arg, len(usages))
	for i, u := range usages {
		args[i] = core.String(string(u))
	}
	return core.Array(args...)
}

// Import reads a key. If it is not extractable, the browser never gives it
// back, even to this program.
func Import(a Algorithm, f Format, data []byte, extractable bool, usages ...Usage) (Key, error) {
	r, err := call(nImport, core.String(string(f)), core.Bytes(data), a.arg(a.key), core.Bool(extractable), usagesArg(usages))
	return Key{r}, err
}

// Generate makes a secret key, for HMAC and AES.
func Generate(a Algorithm, extractable bool, usages ...Usage) (Key, error) {
	r, err := call(nGenerate, a.arg(a.key), core.Bool(extractable), usagesArg(usages))
	return Key{r}, err
}

// GeneratePair makes a private key and its public key, for the other
// algorithms. The public key is always extractable.
func GeneratePair(a Algorithm, extractable bool, usages ...Usage) (private, public Key, err error) {
	r, err := call(nGenerate, a.arg(a.key), core.Bool(extractable), usagesArg(usages))
	if err != nil {
		return Key{}, Key{}, err
	}
	defer r.Release()
	if private.Ref, err = r.Get(nPrivate); err != nil {
		return Key{}, Key{}, err
	}
	if public.Ref, err = r.Get(nPublicKey); err != nil {
		private.Release()
		return Key{}, Key{}, err
	}
	return private, public, nil
}

var nPublicKey = core.N("publicKey")

// Export returns an extractable key.
func (k Key) Export(f Format) ([]byte, error) {
	return bytes(call(nExport, core.String(string(f)), k.Ref.Arg()))
}

// Sign returns the signature of data.
func (k Key) Sign(a Algorithm, data []byte) ([]byte, error) {
	return bytes(call(nSign, a.arg(a.op), k.Ref.Arg(), core.Bytes(data)))
}

// Verify reports whether signature is the one of data.
func (k Key) Verify(a Algorithm, signature, data []byte) (bool, error) {
	r, err := call(nVerify, a.arg(a.op), k.Ref.Arg(), core.Bytes(signature), core.Bytes(data))
	if err != nil {
		return false, err
	}
	defer r.Release()
	return r.Bool()
}

// Encrypt encrypts data.
func (k Key) Encrypt(a Algorithm, data []byte) ([]byte, error) {
	return bytes(call(nEncrypt, a.arg(a.op), k.Ref.Arg(), core.Bytes(data)))
}

// Decrypt decrypts data. With AESGCM, it fails if data was changed.
func (k Key) Decrypt(a Algorithm, data []byte) ([]byte, error) {
	return bytes(call(nDecrypt, a.arg(a.op), k.Ref.Arg(), core.Bytes(data)))
}

// DeriveBits returns n bits, a multiple of 8, for PBKDF2, HKDF, ECDH and X25519.
func (k Key) DeriveBits(a Algorithm, n int) ([]byte, error) {
	return bytes(call(nDerive, a.arg(a.op), k.Ref.Arg(), core.Int(n)))
}
