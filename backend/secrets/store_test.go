package secrets_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/crypto"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/secrets"
)

func TestSecretRoundTripEncrypted(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	key := hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize))
	store, err := secrets.New(pool, key)
	require.NoError(t, err)

	plain := []byte("sk-live-not-for-logs")
	require.NoError(t, store.Put(ctx, "openai_api_key", plain))

	var ciphertext []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE name = $1`, "openai_api_key").Scan(&ciphertext))
	assert.False(t, bytes.Contains(ciphertext, plain))
	assert.NotEqual(t, plain, ciphertext)

	got, ok, err := store.Get(ctx, "openai_api_key")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, plain, got)

	has, err := store.Has(ctx, "openai_api_key")
	require.NoError(t, err)
	assert.True(t, has)
}

func TestSecretWrongKey(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, err := secrets.New(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)
	require.NoError(t, store.Put(ctx, "openai_api_key", []byte("secret")))

	other, err := secrets.New(pool, hex.EncodeToString(bytes.Repeat([]byte{0x44}, crypto.KeySize)))
	require.NoError(t, err)
	_, _, err = other.Get(ctx, "openai_api_key")
	require.Error(t, err)
	assert.ErrorContains(t, err, "decrypt")
}
