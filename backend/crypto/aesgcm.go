// Package crypto encrypts secrets at rest with AES-GCM.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ErrNoKey means ENCRYPTION_KEY is missing, so a value cannot be stored or read.
var ErrNoKey = errors.New("ENCRYPTION_KEY is required to store or read encrypted values")

// Key is a parsed ENCRYPTION_KEY. The zero value means no key is configured.
type Key struct {
	raw []byte
}

// LoadKey parses raw. An empty value returns a zero Key, which is allowed until
// a secret is stored or read.
func LoadKey(raw string) (Key, error) {
	if strings.TrimSpace(raw) == "" {
		return Key{}, nil
	}

	b, err := ParseKey(raw)
	if err != nil {
		return Key{}, err
	}

	return Key{raw: b}, nil
}

// Set reports whether a key is configured.
func (k Key) Set() bool {
	return len(k.raw) == KeySize
}

// Encrypt seals plaintext. A zero Key returns ErrNoKey.
func (k Key) Encrypt(plaintext []byte) ([]byte, error) {
	if !k.Set() {
		return nil, ErrNoKey
	}

	return Encrypt(k.raw, plaintext)
}

// Decrypt opens ciphertext. A zero Key returns ErrNoKey.
func (k Key) Decrypt(ciphertext []byte) ([]byte, error) {
	if !k.Set() {
		return nil, ErrNoKey
	}

	return Decrypt(k.raw, ciphertext)
}

// KeySize is the AES-256 key length in bytes.
const KeySize = 32

// ParseKey accepts a 32-byte key as hex, standard or raw base64, or raw bytes.
func ParseKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("ENCRYPTION_KEY is required")
	}

	if b, err := hex.DecodeString(raw); err == nil && len(b) == KeySize {
		return b, nil
	}

	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == KeySize {
		return b, nil
	}

	if b, err := base64.RawStdEncoding.DecodeString(raw); err == nil && len(b) == KeySize {
		return b, nil
	}

	if len(raw) == KeySize {
		return []byte(raw), nil
	}

	return nil, fmt.Errorf("ENCRYPTION_KEY must be 32 bytes, or 32 bytes encoded as hex or base64")
}

// Encrypt seals plaintext with AES-GCM. Seal prepends a random nonce.
func Encrypt(key, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	return gcm.Seal(nil, nil, plaintext, nil), nil
}

// Decrypt opens a ciphertext produced by Encrypt.
func Decrypt(key, ciphertext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	plain, err := gcm.Open(nil, nil, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	return plain, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("encryption key must be %d bytes", KeySize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes cipher: %w", err)
	}

	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("aes-gcm: %w", err)
	}

	return gcm, nil
}
