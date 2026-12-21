package integrations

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

// Credentials stores encrypted tokens in integration_credentials.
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
func (c *Credentials) Get(ctx context.Context, integration, name string) ([]byte, bool, error) {
	var ciphertext []byte
	err := c.pool.QueryRow(ctx, `
		SELECT ciphertext FROM integration_credentials
		WHERE integration = $1 AND name = $2
	`, integration, name).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("load credential %s/%s: %w", integration, name, err)
	}
	plain, err := c.key.Decrypt(ciphertext)
	if err != nil {
		if errors.Is(err, ErrNoKey) {
			return nil, false, err
		}
		return nil, false, fmt.Errorf("decrypt credential %s/%s: %w", integration, name, err)
	}
	return plain, true, nil
}

// Put encrypts and stores plaintext for integration and name.
func (c *Credentials) Put(ctx context.Context, integration, name string, plaintext []byte) error {
	ciphertext, err := c.key.Encrypt(plaintext)
	if err != nil {
		if errors.Is(err, ErrNoKey) {
			return err
		}
		return fmt.Errorf("encrypt credential %s/%s: %w", integration, name, err)
	}
	_, err = c.pool.Exec(ctx, `
		INSERT INTO integration_credentials (integration, name, ciphertext, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (integration, name) DO UPDATE
		SET ciphertext = EXCLUDED.ciphertext, updated_at = now()
	`, integration, name, ciphertext)
	if err != nil {
		return fmt.Errorf("store credential %s/%s: %w", integration, name, err)
	}
	return nil
}

// Delete removes the named credential. Missing rows are not an error.
func (c *Credentials) Delete(ctx context.Context, integration, name string) error {
	_, err := c.pool.Exec(ctx, `
		DELETE FROM integration_credentials WHERE integration = $1 AND name = $2
	`, integration, name)
	if err != nil {
		return fmt.Errorf("delete credential %s/%s: %w", integration, name, err)
	}
	return nil
}
