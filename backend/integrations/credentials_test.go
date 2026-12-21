package integrations_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/crypto"
	"github.com/jack-barr3tt/donna/backend/integrations"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestCredentialRoundTripEncrypted(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	key := hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize))
	store, err := integrations.NewCredentials(pool, key)
	require.NoError(t, err)

	plain := []byte("mcp-token-not-for-logs")
	require.NoError(t, store.Put(ctx, "vikunja", "token", plain))

	var ciphertext []byte
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT ciphertext FROM integration_credentials WHERE integration = $1 AND name = $2
	`, "vikunja", "token").Scan(&ciphertext))
	assert.False(t, bytes.Contains(ciphertext, plain))
	assert.NotEqual(t, plain, ciphertext)

	got, ok, err := store.Get(ctx, "vikunja", "token")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, plain, got)

	require.NoError(t, store.Delete(ctx, "vikunja", "token"))
	_, ok, err = store.Get(ctx, "vikunja", "token")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestCredentialWrongKey(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, err := integrations.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)
	require.NoError(t, store.Put(ctx, "vikunja", "token", []byte("secret")))

	other, err := integrations.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x44}, crypto.KeySize)))
	require.NoError(t, err)
	_, _, err = other.Get(ctx, "vikunja", "token")
	require.Error(t, err)
	assert.ErrorContains(t, err, "decrypt")
}
