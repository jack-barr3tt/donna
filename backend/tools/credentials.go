// Package tools is the catalogue, MCP client and server credentials (spec §3.2).
package tools

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/crypto"
)

// ErrNoKey means ENCRYPTION_KEY is missing, so a credential cannot be stored or read.
var ErrNoKey = crypto.ErrNoKey

// Credentials stores encrypted tokens in tool_credentials.
type Credentials struct {
	pool *pgxpool.Pool
	key  crypto.Key
}

// NewCredentials returns a store. An empty encryption key is allowed until a credential is stored.
func NewCredentials(pool *pgxpool.Pool, encryptionKey string) (*Credentials, error) {
	key, err := crypto.LoadKey(encryptionKey)
	if err != nil {
		return nil, err
	}

	return &Credentials{pool: pool, key: key}, nil
}

// Get decrypts the named credential. ok is false when no row exists.
func (c *Credentials) Get(ctx context.Context, server, name string) ([]byte, bool, error) {
	var ciphertext []byte

	err := c.pool.QueryRow(ctx, `
		SELECT ciphertext FROM tool_credentials
		WHERE server = $1 AND name = $2
	`, server, name).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("load credential %s/%s: %w", server, name, err)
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

	_, err = c.pool.Exec(ctx, `
		INSERT INTO tool_credentials (server, name, ciphertext, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (server, name) DO UPDATE
		SET ciphertext = EXCLUDED.ciphertext, updated_at = now()
	`, server, name, ciphertext)
	if err != nil {
		return fmt.Errorf("store credential %s/%s: %w", server, name, err)
	}

	return nil
}

// Delete removes the named credential. Missing rows are not an error.
func (c *Credentials) Delete(ctx context.Context, server, name string) error {
	_, err := c.pool.Exec(ctx, `
		DELETE FROM tool_credentials WHERE server = $1 AND name = $2
	`, server, name)
	if err != nil {
		return fmt.Errorf("delete credential %s/%s: %w", server, name, err)
	}

	return nil
}

// DeleteServer removes every credential stored for server. Missing rows are not an error.
func (c *Credentials) DeleteServer(ctx context.Context, server string) error {
	_, err := c.pool.Exec(ctx, `
		DELETE FROM tool_credentials WHERE server = $1
	`, server)
	if err != nil {
		return fmt.Errorf("delete credentials for %s: %w", server, err)
	}

	return nil
}
