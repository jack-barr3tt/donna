// Package tools is the catalogue, MCP client and server credentials.
package tools

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/store"
)

// ErrNoKey means ENCRYPTION_KEY is missing, so a credential cannot be stored or read.
var ErrNoKey = crypto.ErrNoKey

// Credentials stores encrypted tokens in tool_credentials.
type Credentials struct {
	db  *store.Store
	key crypto.Key
}

// NewCredentials returns a store. An empty encryption key is allowed until a credential is stored.
func NewCredentials(pool *pgxpool.Pool, encryptionKey string) (*Credentials, error) {
	key, err := crypto.LoadKey(encryptionKey)
	if err != nil {
		return nil, err
	}

	return &Credentials{db: store.New(pool), key: key}, nil
}

// Get decrypts the named credential. ok is false when no row exists.
func (c *Credentials) Get(ctx context.Context, server, name string) ([]byte, bool, error) {
	ciphertext, ok, err := c.db.GetToolCredentialCiphertext(ctx, server, name)
	if err != nil || !ok {
		return nil, ok, err
	}

	plain, err := c.key.Decrypt(ciphertext)
	if err != nil {
		if errors.Is(err, ErrNoKey) {
			return nil, false, err
		}

		return nil, false, fmt.Errorf("decrypt credential %s/%s: %w", server, name, err)
	}

	return plain, true, nil
}

// Put encrypts and stores plaintext for server and name.
func (c *Credentials) Put(ctx context.Context, server, name string, plaintext []byte) error {
	ciphertext, err := c.key.Encrypt(plaintext)
	if err != nil {
		if errors.Is(err, ErrNoKey) {
			return err
		}

		return fmt.Errorf("encrypt credential %s/%s: %w", server, name, err)
	}

	return c.db.PutToolCredentialCiphertext(ctx, server, name, ciphertext)
}

// ListNames returns credential names stored for server.
func (c *Credentials) ListNames(ctx context.Context, server string) ([]string, error) {
	return c.db.ListToolCredentialNames(ctx, server)
}

// Delete removes the named credential. Missing rows are not an error.
func (c *Credentials) Delete(ctx context.Context, server, name string) error {
	return c.db.DeleteToolCredential(ctx, server, name)
}

// DeleteServer removes every credential stored for server. Missing rows are not an error.
func (c *Credentials) DeleteServer(ctx context.Context, server string) error {
	return c.db.DeleteToolCredentials(ctx, server)
}
