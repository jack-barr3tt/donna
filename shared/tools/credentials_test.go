package tools_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func TestCredentialRoundTripEncrypted(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	key := hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize))
	store, err := tools.NewCredentials(pool, key)
	require.NoError(t, err)

	plain := []byte("mcp-token-not-for-logs")
	require.NoError(t, store.Put(ctx, "tasks", "token", plain))

	var ciphertext []byte
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT ciphertext FROM tool_credentials WHERE server = $1 AND name = $2
	`, "tasks", "token").Scan(&ciphertext))
	assert.False(t, bytes.Contains(ciphertext, plain))
	assert.NotEqual(t, plain, ciphertext)

	got, ok, err := store.Get(ctx, "tasks", "token")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, plain, got)

	require.NoError(t, store.Delete(ctx, "tasks", "token"))
	_, ok, err = store.Get(ctx, "tasks", "token")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestCredentialWrongKey(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, err := tools.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)
	require.NoError(t, store.Put(ctx, "tasks", "token", []byte("secret")))

	other, err := tools.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x44}, crypto.KeySize)))
	require.NoError(t, err)
	_, _, err = other.Get(ctx, "tasks", "token")
	require.Error(t, err)
	assert.ErrorContains(t, err, "decrypt")
}
