package crypto_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/crypto"
)

func TestEncryptRoundTrip(t *testing.T) {
	key, err := crypto.ParseKey(hex.EncodeToString(bytes.Repeat([]byte{0x11}, crypto.KeySize)))
	require.NoError(t, err)

	plain := []byte("sk-test-openai-key")
	sealed, err := crypto.Encrypt(key, plain)
	require.NoError(t, err)
	assert.False(t, bytes.Contains(sealed, plain))
	assert.NotEqual(t, plain, sealed)

	got, err := crypto.Decrypt(key, sealed)
	require.NoError(t, err)
	assert.Equal(t, plain, got)
}

func TestDecryptWrongKey(t *testing.T) {
	key, err := crypto.ParseKey(hex.EncodeToString(bytes.Repeat([]byte{0x11}, crypto.KeySize)))
	require.NoError(t, err)
	other, err := crypto.ParseKey(hex.EncodeToString(bytes.Repeat([]byte{0x22}, crypto.KeySize)))
	require.NoError(t, err)

	sealed, err := crypto.Encrypt(key, []byte("secret"))
	require.NoError(t, err)
	_, err = crypto.Decrypt(other, sealed)
	require.Error(t, err)
	assert.ErrorContains(t, err, "decrypt")
}

func TestParseKeyRejectsShortValue(t *testing.T) {
	_, err := crypto.ParseKey("too-short")
	require.Error(t, err)
}

func TestLoadKeyEmptyIsUnset(t *testing.T) {
	key, err := crypto.LoadKey("  ")
	require.NoError(t, err)
	assert.False(t, key.Set())
	_, err = key.Encrypt([]byte("secret"))
	require.ErrorIs(t, err, crypto.ErrNoKey)
}

func TestKeyRoundTrip(t *testing.T) {
	key, err := crypto.LoadKey(hex.EncodeToString(bytes.Repeat([]byte{0x11}, crypto.KeySize)))
	require.NoError(t, err)
	require.True(t, key.Set())

	sealed, err := key.Encrypt([]byte("shared-helper"))
	require.NoError(t, err)
	got, err := key.Decrypt(sealed)
	require.NoError(t, err)
	assert.Equal(t, []byte("shared-helper"), got)
}

func TestDecryptOpensNoncePrefixedCiphertext(t *testing.T) {
	key, err := crypto.ParseKey(hex.EncodeToString(bytes.Repeat([]byte{0x11}, crypto.KeySize)))
	require.NoError(t, err)

	plain := []byte("stored-secret")
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)

	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	require.NoError(t, err)

	sealed := gcm.Seal(nonce, nonce, plain, nil)

	got, err := crypto.Decrypt(key, sealed)
	require.NoError(t, err)
	assert.Equal(t, plain, got)
}

func TestDecryptRejectsShortCiphertext(t *testing.T) {
	key, err := crypto.ParseKey(hex.EncodeToString(bytes.Repeat([]byte{0x11}, crypto.KeySize)))
	require.NoError(t, err)

	_, err = crypto.Decrypt(key, []byte("short"))
	require.Error(t, err)
	assert.ErrorContains(t, err, "decrypt")
}
