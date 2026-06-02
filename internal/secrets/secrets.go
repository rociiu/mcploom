// Package secrets provides envelope-free symmetric encryption for secrets that
// must be stored at rest (API keys, OAuth client secrets, basic-auth
// passwords, etc.).
//
// It uses AES-256-GCM with a 96-bit random nonce. The nonce is prepended to the
// ciphertext and the whole blob is base64 (std, padded) encoded for storage in
// a text/JSONB column.
//
// The master key is supplied via the MCPLOOM_MASTER_KEY environment variable
// and MUST be 32 bytes. It may be provided either as 64 hex characters or as a
// base64-encoded 32-byte value. Plaintext secrets are never logged and are
// never returned to the frontend.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// ErrInvalidKey is returned when the master key cannot be decoded to 32 bytes.
var ErrInvalidKey = errors.New("secrets: master key must decode to 32 bytes (AES-256)")

// ErrMalformedCiphertext is returned when a ciphertext is too short or
// otherwise cannot be authenticated/decrypted.
var ErrMalformedCiphertext = errors.New("secrets: malformed or tampered ciphertext")

// Cipher encrypts and decrypts secrets with a fixed master key.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher constructs a Cipher from a raw 32-byte key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secrets: new cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secrets: new gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// NewCipherFromString decodes a master key supplied as hex (64 chars) or
// base64 (standard encoding) and returns a Cipher.
func NewCipherFromString(s string) (*Cipher, error) {
	key, err := decodeKey(s)
	if err != nil {
		return nil, err
	}
	return NewCipher(key)
}

// decodeKey accepts a 32-byte key encoded as either hex or base64.
func decodeKey(s string) ([]byte, error) {
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	// Last resort: raw 32-byte string.
	if len(s) == 32 {
		return []byte(s), nil
	}
	return nil, ErrInvalidKey
}

// Encrypt seals plaintext and returns a base64-encoded (nonce || ciphertext).
func (c *Cipher) Encrypt(plaintext []byte) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("secrets: read nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// EncryptString is a convenience wrapper around Encrypt.
func (c *Cipher) EncryptString(plaintext string) (string, error) {
	return c.Encrypt([]byte(plaintext))
}

// Decrypt reverses Encrypt. It returns ErrMalformedCiphertext if the blob is
// too short or fails authentication (e.g. tampering or wrong key).
func (c *Cipher) Decrypt(encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrMalformedCiphertext
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return nil, ErrMalformedCiphertext
	}
	nonce, ciphertext := raw[:ns], raw[ns:]
	plaintext, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrMalformedCiphertext
	}
	return plaintext, nil
}

// DecryptString is a convenience wrapper around Decrypt.
func (c *Cipher) DecryptString(encoded string) (string, error) {
	b, err := c.Decrypt(encoded)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// GenerateKey returns a fresh random 32-byte key, base64-encoded. Useful for
// bootstrapping a deployment (`mcploom gen-key`).
func GenerateKey() (string, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(key), nil
}
