package auth

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// DevPassword is the local development account password. Production never sets it.
const DevPassword = "donna-local-dev"

// DevAccountEnabled reports whether DONNA_DEV_ACCOUNT asks for the local account.
func DevAccountEnabled(flag string) bool {
	switch strings.ToLower(strings.TrimSpace(flag)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// ApplyDevAccount creates or resets the local development account.
// It is a no-op when flag is unset. A non-loopback public URL is refused.
func (s *Service) ApplyDevAccount(ctx context.Context, publicURL, flag string) error {
	if !DevAccountEnabled(flag) {
		return nil
	}

	if !loopbackPublicURL(publicURL) {
		return fmt.Errorf("DONNA_DEV_ACCOUNT is set but server.public_url is not local")
	}

	return s.setPassword(ctx, DevPassword)
}

func (s *Service) setPassword(ctx context.Context, password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}

	tag, err := s.pool.Exec(ctx, `UPDATE account SET password_hash = $1`, hash)
	if err != nil {
		return fmt.Errorf("update account password: %w", err)
	}

	if tag.RowsAffected() > 0 {
		return nil
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO account (id, password_hash) VALUES ($1, $2)
	`, uuid.New(), hash)
	if err != nil {
		if isUniqueViolation(err) {
			_, err = s.pool.Exec(ctx, `UPDATE account SET password_hash = $1`, hash)
			if err != nil {
				return fmt.Errorf("update account password: %w", err)
			}

			return nil
		}

		return fmt.Errorf("insert account: %w", err)
	}

	return nil
}

func loopbackPublicURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}

	switch parsed.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}
