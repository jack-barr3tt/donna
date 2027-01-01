package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// HasSecret reports whether a ciphertext is stored for name.
func (s *Store) HasSecret(ctx context.Context, name string) (bool, error) {
	var n int

	err := s.db.QueryRow(ctx, `SELECT 1 FROM app_secrets WHERE name = $1`, name).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("lookup secret %s: %w", name, err)
	}

	return true, nil
}

// GetSecretCiphertext returns the stored ciphertext. ok is false when no row exists.
func (s *Store) GetSecretCiphertext(ctx context.Context, name string) ([]byte, bool, error) {
	var ciphertext []byte

	err := s.db.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE name = $1`, name).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("load secret %s: %w", name, err)
	}

	return ciphertext, true, nil
}

// PutSecretCiphertext stores ciphertext for name.
func (s *Store) PutSecretCiphertext(ctx context.Context, name string, ciphertext []byte) error {
	_, err := s.db.Exec(ctx, `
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

// ListToolCredentialNames returns credential names stored for server.
func (s *Store) ListToolCredentialNames(ctx context.Context, server string) ([]string, error) {
	rows, err := s.db.Query(ctx, `
		SELECT name FROM tool_credentials
		WHERE server = $1
		ORDER BY name
	`, server)
	if err != nil {
		return nil, fmt.Errorf("list credentials for %s: %w", server, err)
	}

	return collect(rows, "list credentials for "+server, func(row rowScanner) (string, error) {
		var name string
		if err := row.Scan(&name); err != nil {
			return "", err
		}

		return name, nil
	})
}

// GetToolCredentialCiphertext returns a stored tool credential. ok is false when missing.
func (s *Store) GetToolCredentialCiphertext(ctx context.Context, server, name string) ([]byte, bool, error) {
	var ciphertext []byte

	err := s.db.QueryRow(ctx, `
		SELECT ciphertext FROM tool_credentials
		WHERE server = $1 AND name = $2
	`, server, name).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("load credential %s/%s: %w", server, name, err)
	}

	return ciphertext, true, nil
}

// PutToolCredentialCiphertext stores a tool credential.
func (s *Store) PutToolCredentialCiphertext(ctx context.Context, server, name string, ciphertext []byte) error {
	_, err := s.db.Exec(ctx, `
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

// DeleteToolCredential removes the named credential.
func (s *Store) DeleteToolCredential(ctx context.Context, server, name string) error {
	_, err := s.db.Exec(ctx, `
		DELETE FROM tool_credentials WHERE server = $1 AND name = $2
	`, server, name)
	if err != nil {
		return fmt.Errorf("delete credential %s/%s: %w", server, name, err)
	}

	return nil
}

// DeleteToolCredentials removes every credential stored for server.
func (s *Store) DeleteToolCredentials(ctx context.Context, server string) error {
	_, err := s.db.Exec(ctx, `
		DELETE FROM tool_credentials WHERE server = $1
	`, server)
	if err != nil {
		return fmt.Errorf("delete credentials for %s: %w", server, err)
	}

	return nil
}
