// Package secrets stores named encrypted blobs in app_secrets.
package secrets

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/crypto"
)

// ErrNoKey means ENCRYPTION_KEY is missing, so a secret cannot be stored or read.
var ErrNoKey = crypto.ErrNoKey

// Store encrypts named secrets with ENCRYPTION_KEY.
type Store struct {
	pool *pgxpool.Pool
	key  crypto.Key
}

// New returns a store. An empty encryption key is allowed until a secret is stored.
// A non-empty key that cannot be parsed fails.
func New(pool *pgxpool.Pool, encryptionKey string) (*Store, error) {
	key, err := crypto.LoadKey(encryptionKey)
	if err != nil {
		return nil, err
	}

	return &Store{pool: pool, key: key}, nil
}

// Has reports whether a ciphertext is stored for name.
func (s *Store) Has(ctx context.Context, name string) (bool, error) {
	var n int

	err := s.pool.QueryRow(ctx, `SELECT 1 FROM app_secrets WHERE name = $1`, name).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("lookup secret %s: %w", name, err)
	}

	return true, nil
}

// Get decrypts the named secret. ok is false when no row exists.
func (s *Store) Get(ctx context.Context, name string) ([]byte, bool, error) {
	var ciphertext []byte

	err := s.pool.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE name = $1`, name).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("load secret %s: %w", name, err)
	}

	plain, err := s.key.Decrypt(ciphertext)
	if err != nil {
		if errors.Is(err, ErrNoKey) {
			return nil, false, err
		}

		return nil, false, fmt.Errorf("decrypt secret %s: %w", name, err)
	}

	return plain, true, nil
}

// Put encrypts and stores plaintext for name.
func (s *Store) Put(ctx context.Context, name string, plaintext []byte) error {
	ciphertext, err := s.key.Encrypt(plaintext)
	if err != nil {
		if errors.Is(err, ErrNoKey) {
			return err
		}

		return fmt.Errorf("encrypt secret %s: %w", name, err)
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO app_secrets (name, ciphertext, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (name) DO UPDATE
		SET ciphertext = EXCLUDED.ciphertext, updated_at = now()
	`, name, ciphertext)
	if err != nil {
		return fmt.Errorf("store secret %s: %w", name, err)
	}

	return nil
}
