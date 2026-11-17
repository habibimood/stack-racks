// Package secretbox encrypts small secrets (Plaid access tokens) at rest with
// AES-256-GCM from the standard library.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// version prefixes every ciphertext so the format or key can change later.
const version byte = 1

var ErrDecrypt = errors.New("decrypt failed: wrong key or corrupted data")

type Box struct {
	aead cipher.AEAD
}

// New builds a Box from a base64-encoded 32-byte key (standard encoding).
func New(keyB64 string) (*Box, error) {
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return nil, errors.New("encryption key must be base64")
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must decode to 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext. additionalData binds the ciphertext to its context
// (e.g. the Plaid item_id) so a ciphertext copied to another row won't decrypt.
// Output layout: version(1) | nonce(12) | ciphertext+tag.
func (b *Box) Seal(plaintext, additionalData []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	out := make([]byte, 0, 1+len(nonce)+len(plaintext)+b.aead.Overhead())
	out = append(out, version)
	out = append(out, nonce...)
	return b.aead.Seal(out, nonce, plaintext, additionalData), nil
}

// Open decrypts data produced by Seal with the same additionalData.
func (b *Box) Open(data, additionalData []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(data) < 1+ns+b.aead.Overhead() || data[0] != version {
		return nil, ErrDecrypt
	}
	pt, err := b.aead.Open(nil, data[1:1+ns], data[1+ns:], additionalData)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}
