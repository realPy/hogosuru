//go:build js && wasm

package webcrypto

import "github.com/realPy/hogosuru/v2/core"

// Hash is a hash function.
type Hash string

const (
	SHA1   Hash = "SHA-1" // not secure, for old formats only
	SHA256 Hash = "SHA-256"
	SHA384 Hash = "SHA-384"
	SHA512 Hash = "SHA-512"
)

// Curve is an elliptic curve.
type Curve string

const (
	P256 Curve = "P-256"
	P384 Curve = "P-384"
	P521 Curve = "P-521"
)

// Algorithm is an algorithm with its parameters.
type Algorithm struct {
	name string
	key  []param // to import or generate a key
	op   []param // to use it
}

type param struct {
	name  *core.Name
	value core.Arg
}

var (
	nName       = core.N("name")
	nHash       = core.N("hash")
	nLength     = core.N("length")
	nCurve      = core.N("namedCurve")
	nSaltLength = core.N("saltLength")
	nIV         = core.N("iv")
	nTagLength  = core.N("tagLength")
	nAAD        = core.N("additionalData")
	nCounter    = core.N("counter")
	nLabel      = core.N("label")
	nSalt       = core.N("salt")
	nIterations = core.N("iterations")
	nInfo       = core.N("info")
	nPublic     = core.N("public")
	nModulus    = core.N("modulusLength")
	nExponent   = core.N("publicExponent")
)

func (a Algorithm) arg(params []param) core.Arg {
	var f core.Fields
	f.Add(nName, core.String(a.name))
	for _, p := range params {
		f.Add(p.name, p.value)
	}
	return f.Arg()
}

// Bits gives the size, in bits, of the key made by Generate: 128, 192 or 256
// for AES, and 2048 or more for RSA. They default to 256 and 2048. For HMAC,
// the default is the size of the block of the hash.
func (a Algorithm) Bits(n int) Algorithm {
	name := nLength
	if len(a.name) > 3 && a.name[:3] == "RSA" {
		name = nModulus
	}
	var key []param
	for _, p := range a.key {
		if p.name != name {
			key = append(key, p)
		}
	}
	a.key = append(key, param{name, core.Int(n)})
	return a
}

func hash(h Hash) param { return param{nHash, core.String(string(h))} }

// HMAC signs and verifies with a secret.
func HMAC(h Hash) Algorithm { return Algorithm{name: "HMAC", key: []param{hash(h)}} }

func rsa(name string, h Hash, op ...param) Algorithm {
	return Algorithm{name: name, op: op, key: []param{
		hash(h), {nModulus, core.Int(2048)}, {nExponent, core.Bytes([]byte{1, 0, 1})},
	}}
}

// RSAPKCS1v15 signs and verifies, as RS256 in a JWT.
func RSAPKCS1v15(h Hash) Algorithm { return rsa("RSASSA-PKCS1-v1_5", h) }

// RSAPSS signs and verifies, as PS256 in a JWT, which uses a salt of the size
// of the hash.
func RSAPSS(h Hash, saltLength int) Algorithm {
	return rsa("RSA-PSS", h, param{nSaltLength, core.Int(saltLength)})
}

// RSAOAEP encrypts and decrypts short messages. The label may be nil.
func RSAOAEP(h Hash, label []byte) Algorithm {
	if label == nil {
		return rsa("RSA-OAEP", h)
	}
	return rsa("RSA-OAEP", h, param{nLabel, core.Bytes(label)})
}

// ECDSA signs and verifies, as ES256 in a JWT. A signature is the numbers r and
// s one after the other, and not in ASN.1 as for Go.
func ECDSA(c Curve, h Hash) Algorithm {
	return Algorithm{name: "ECDSA", key: []param{{nCurve, core.String(string(c))}}, op: []param{hash(h)}}
}

// Ed25519 signs and verifies, as EdDSA in a JWT. It is missing from the browsers
// older than 2025.
func Ed25519() Algorithm { return Algorithm{name: "Ed25519"} }

func aes(name string, op ...param) Algorithm {
	return Algorithm{name: name, key: []param{{nLength, core.Int(256)}}, op: op}
}

// AESGCM encrypts and decrypts, detecting any change. A nonce of 12 bytes must
// never be used twice with the same key. additional, which may be nil, is
// authenticated but not encrypted.
func AESGCM(nonce, additional []byte) Algorithm {
	op := []param{{nIV, core.Bytes(nonce)}, {nTagLength, core.Int(128)}}
	if additional != nil {
		op = append(op, param{nAAD, core.Bytes(additional)})
	}
	return aes("AES-GCM", op...)
}

// AESCBC encrypts and decrypts, with the padding PKCS #7. It does not detect
// changes: prefer AESGCM.
func AESCBC(iv []byte) Algorithm { return aes("AES-CBC", param{nIV, core.Bytes(iv)}) }

// AESCTR encrypts and decrypts. The last bits of the block counter, as many as
// length, are incremented. It does not detect changes: prefer AESGCM.
func AESCTR(counter []byte, length int) Algorithm {
	return aes("AES-CTR", param{nCounter, core.Bytes(counter)}, param{nLength, core.Int(length)})
}

// PBKDF2 derives a key from a password.
func PBKDF2(h Hash, salt []byte, iterations int) Algorithm {
	return Algorithm{name: "PBKDF2", op: []param{hash(h), {nSalt, core.Bytes(salt)}, {nIterations, core.Int(iterations)}}}
}

// HKDF derives keys from a secret.
func HKDF(h Hash, salt, info []byte) Algorithm {
	return Algorithm{name: "HKDF", op: []param{hash(h), {nSalt, core.Bytes(salt)}, {nInfo, core.Bytes(info)}}}
}

// ECDH derives a secret from a private key and the public key of the other
// side. To import or generate a key, public is not used: give the zero Key.
func ECDH(c Curve, public Key) Algorithm {
	return Algorithm{name: "ECDH", key: []param{{nCurve, core.String(string(c))}}, op: []param{{nPublic, public.Ref.Arg()}}}
}

// X25519 is ECDH with another curve. It is missing from the browsers older than
// 2025.
func X25519(public Key) Algorithm {
	return Algorithm{name: "X25519", op: []param{{nPublic, public.Ref.Arg()}}}
}
