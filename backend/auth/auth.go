// Package auth issues per-device API keys and authenticates HTTP requests.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const keyPrefix = "dn_"

// ErrEmptyToken is returned when an APNs token is blank.
var ErrEmptyToken = errors.New("apns_token is required")

// Device is a registered API client.
type Device struct {
	ID         uuid.UUID
	Name       string
	CreatedAt  time.Time
	LastSeenAt *time.Time
	RevokedAt  *time.Time
}

// Store reads and writes device API keys.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a Store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// HashKey returns the SHA-256 hex digest stored for an API key.
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// Create inserts a device and returns the plaintext key. The key is shown once.
func (s *Store) Create(ctx context.Context, name string) (Device, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Device{}, "", fmt.Errorf("device name is required")
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Device{}, "", fmt.Errorf("generate api key: %w", err)
	}

	key := keyPrefix + hex.EncodeToString(raw)
	dev := Device{ID: uuid.New(), Name: name}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO devices (id, name, api_key_hash)
		VALUES ($1, $2, $3)
		RETURNING created_at
	`, dev.ID, dev.Name, HashKey(key)).Scan(&dev.CreatedAt)
	if err != nil {
		return Device{}, "", fmt.Errorf("insert device: %w", err)
	}

	return dev, key, nil
}

// Revoke marks matching active devices as revoked. id or name must be set.
func (s *Store) Revoke(ctx context.Context, id uuid.UUID, name string) (int64, error) {
	name = strings.TrimSpace(name)
	switch {
	case id != uuid.Nil && name != "":
		return 0, fmt.Errorf("revoke by id or name, not both")
	case id != uuid.Nil:
		tag, err := s.pool.Exec(ctx, `
			UPDATE devices SET revoked_at = now()
			WHERE id = $1 AND revoked_at IS NULL
		`, id)
		if err != nil {
			return 0, fmt.Errorf("revoke device: %w", err)
		}

		return tag.RowsAffected(), nil
	case name != "":
		tag, err := s.pool.Exec(ctx, `
			UPDATE devices SET revoked_at = now()
			WHERE name = $1 AND revoked_at IS NULL
		`, name)
		if err != nil {
			return 0, fmt.Errorf("revoke device: %w", err)
		}

		return tag.RowsAffected(), nil
	default:
		return 0, fmt.Errorf("revoke requires --id or --name")
	}
}

// Lookup returns the active device for key, or pgx.ErrNoRows.
func (s *Store) Lookup(ctx context.Context, key string) (Device, error) {
	var dev Device

	err := s.pool.QueryRow(ctx, `
		SELECT id, name, created_at, last_seen_at, revoked_at
		FROM devices
		WHERE api_key_hash = $1 AND revoked_at IS NULL
	`, HashKey(key)).Scan(&dev.ID, &dev.Name, &dev.CreatedAt, &dev.LastSeenAt, &dev.RevokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Device{}, err
		}

		return Device{}, fmt.Errorf("lookup device: %w", err)
	}

	return dev, nil
}

// Touch records that the device was seen.
func (s *Store) Touch(ctx context.Context, id uuid.UUID) error {
	if _, err := s.pool.Exec(ctx, `
		UPDATE devices SET last_seen_at = now() WHERE id = $1
	`, id); err != nil {
		return fmt.Errorf("update last_seen_at: %w", err)
	}

	return nil
}

// SetAPNsToken stores the APNs token for the calling device.
func (s *Store) SetAPNsToken(ctx context.Context, id uuid.UUID, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrEmptyToken
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE devices SET apns_token = $2 WHERE id = $1 AND revoked_at IS NULL
	`, id, token)
	if err != nil {
		return fmt.Errorf("set apns token: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}

	return nil
}

// BearerToken extracts a bearer token from an Authorization header.
func BearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}

	return strings.TrimSpace(header[len(prefix):])
}
