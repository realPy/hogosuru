// Package webcrypto gives access to the Web Crypto API of the browser: hashes,
// signatures, encryption and key derivation, without the size of the packages
// crypto/... of Go.
//
//	sum, err := webcrypto.Digest(webcrypto.SHA256, data)
//
//	alg := webcrypto.HMAC(webcrypto.SHA256)
//	key, err := webcrypto.Import(alg, webcrypto.Raw, secret, false, webcrypto.Verify)
//	if err != nil {
//		return err
//	}
//	defer key.Release()
//	valid, err := key.Verify(alg, signature, message)
//
// Except Random, browsers only offer it on https and localhost: see Available.
// The functions wait for the browser: call them from a goroutine, not from a
// callback.
package webcrypto
