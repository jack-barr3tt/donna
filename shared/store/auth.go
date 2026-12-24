package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Robot is one automation client row.
type Robot struct {
	ID        uuid.UUID
	Name      string
	Endpoints []string
	CreatedAt time.Time
}

// Session is a stored refresh session.
type Session struct {
	ID        uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// AccountExists reports whether the one account row exists.
func (s *Store) AccountExists(ctx context.Context) (bool, error) {
	var exists bool

	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM account)`).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check account: %w", err)
	}

	return exists, nil
}

// InsertAccount creates the one account.
func (s *Store) InsertAccount(ctx context.Context, id uuid.UUID, passwordHash string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO account (id, password_hash) VALUES ($1, $2)
	`, id, passwordHash)
	if err != nil {
		return fmt.Errorf("insert account: %w", err)
	}

	return nil
}

// AccountPasswordHash returns the stored password hash.
func (s *Store) AccountPasswordHash(ctx context.Context) (string, error) {
	var hash string

	err := s.db.QueryRow(ctx, `SELECT password_hash FROM account LIMIT 1`).Scan(&hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}

		return "", fmt.Errorf("load account: %w", err)
	}

	return hash, nil
}

// UpdateAccountPassword sets the password hash. n is the number of rows updated.
func (s *Store) UpdateAccountPassword(ctx context.Context, passwordHash string) (int64, error) {
	tag, err := s.db.Exec(ctx, `UPDATE account SET password_hash = $1`, passwordHash)
	if err != nil {
		return 0, fmt.Errorf("update account password: %w", err)
	}

	return tag.RowsAffected(), nil
}

// InsertSession stores a refresh session.
func (s *Store) InsertSession(ctx context.Context, id uuid.UUID, refreshHash string, expiresAt, lastSeen time.Time) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO sessions (id, refresh_token_hash, expires_at, last_seen_at)
		VALUES ($1, $2, $3, $4)
	`, id, refreshHash, expiresAt, lastSeen)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}

	return nil
}

// GetSessionByRefreshHash locks and returns a session for a refresh token hash.
func (s *Store) GetSessionByRefreshHash(ctx context.Context, refreshHash string) (Session, error) {
	var sess Session

	err := s.db.QueryRow(ctx, `
		SELECT id, expires_at, revoked_at
		FROM sessions
		WHERE refresh_token_hash = $1
		FOR UPDATE
	`, refreshHash).Scan(&sess.ID, &sess.ExpiresAt, &sess.RevokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, ErrNotFound
		}

		return Session{}, fmt.Errorf("lookup session: %w", err)
	}

	return sess, nil
}

// RotateSession replaces the refresh token hash.
func (s *Store) RotateSession(ctx context.Context, id uuid.UUID, refreshHash string, expiresAt, lastSeen time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE sessions
		SET refresh_token_hash = $2, expires_at = $3, last_seen_at = $4
		WHERE id = $1
	`, id, refreshHash, expiresAt, lastSeen)
	if err != nil {
		return fmt.Errorf("rotate refresh token: %w", err)
	}

	return nil
}

// RevokeSessionByRefreshHash revokes a session. n is the number of rows updated.
func (s *Store) RevokeSessionByRefreshHash(ctx context.Context, refreshHash string) (int64, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE sessions
		SET revoked_at = now()
		WHERE refresh_token_hash = $1 AND revoked_at IS NULL
	`, refreshHash)
	if err != nil {
		return 0, fmt.Errorf("revoke session: %w", err)
	}

	return tag.RowsAffected(), nil
}

// GetSession returns a session by ID.
func (s *Store) GetSession(ctx context.Context, id uuid.UUID) (Session, error) {
	var sess Session

	err := s.db.QueryRow(ctx, `
		SELECT expires_at, revoked_at FROM sessions WHERE id = $1
	`, id).Scan(&sess.ExpiresAt, &sess.RevokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, ErrNotFound
		}

		return Session{}, fmt.Errorf("lookup session: %w", err)
	}

	sess.ID = id

	return sess, nil
}

// TouchSession updates last_seen_at.
func (s *Store) TouchSession(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE sessions SET last_seen_at = now() WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("update last_seen_at: %w", err)
	}

	return nil
}

// UpsertDevice stores the APNs token for a device.
func (s *Store) UpsertDevice(ctx context.Context, id uuid.UUID, name, token string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO devices (id, name, apns_token, last_seen_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (id) DO UPDATE
		SET name = EXCLUDED.name, apns_token = EXCLUDED.apns_token, last_seen_at = now()
	`, id, name, token)
	if err != nil {
		return fmt.Errorf("register device: %w", err)
	}

	return nil
}

// ListRobots returns robots that have not been revoked, oldest first.
func (s *Store) ListRobots(ctx context.Context) ([]Robot, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, name, endpoints, created_at
		FROM robots
		WHERE revoked_at IS NULL
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list robots: %w", err)
	}
	defer rows.Close()

	var out []Robot

	for rows.Next() {
		var robot Robot
		if err := rows.Scan(&robot.ID, &robot.Name, &robot.Endpoints, &robot.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan robot: %w", err)
		}

		if robot.Endpoints == nil {
			robot.Endpoints = []string{}
		}

		out = append(out, robot)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list robots: %w", err)
	}

	if out == nil {
		out = []Robot{}
	}

	return out, nil
}

// InsertRobot stores a named robot and returns created_at.
func (s *Store) InsertRobot(ctx context.Context, id uuid.UUID, name, credentialHash string, endpoints []string) (time.Time, error) {
	var created time.Time

	if endpoints == nil {
		endpoints = []string{}
	}

	err := s.db.QueryRow(ctx, `
		INSERT INTO robots (id, name, credential_hash, endpoints)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at
	`, id, name, credentialHash, endpoints).Scan(&created)
	if err != nil {
		return time.Time{}, fmt.Errorf("insert robot: %w", err)
	}

	return created, nil
}

// UpdateRobotEndpoints replaces the operation IDs a robot may call. n is the number of rows updated.
func (s *Store) UpdateRobotEndpoints(ctx context.Context, id uuid.UUID, endpoints []string) (int64, error) {
	if endpoints == nil {
		endpoints = []string{}
	}

	tag, err := s.db.Exec(ctx, `
		UPDATE robots
		SET endpoints = $2
		WHERE id = $1 AND revoked_at IS NULL
	`, id, endpoints)
	if err != nil {
		return 0, fmt.Errorf("update robot endpoints: %w", err)
	}

	return tag.RowsAffected(), nil
}

// GetRobot returns a robot that has not been revoked.
func (s *Store) GetRobot(ctx context.Context, id uuid.UUID) (Robot, error) {
	var robot Robot

	err := s.db.QueryRow(ctx, `
		SELECT id, name, endpoints, created_at
		FROM robots
		WHERE id = $1 AND revoked_at IS NULL
	`, id).Scan(&robot.ID, &robot.Name, &robot.Endpoints, &robot.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Robot{}, ErrNotFound
		}

		return Robot{}, fmt.Errorf("get robot: %w", err)
	}

	if robot.Endpoints == nil {
		robot.Endpoints = []string{}
	}

	return robot, nil
}

// RevokeRobot marks a robot revoked. n is the number of rows updated.
func (s *Store) RevokeRobot(ctx context.Context, id uuid.UUID) (int64, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE robots
		SET revoked_at = now()
		WHERE id = $1 AND revoked_at IS NULL
	`, id)
	if err != nil {
		return 0, fmt.Errorf("revoke robot: %w", err)
	}

	return tag.RowsAffected(), nil
}

// GetRobotByCredentialHash returns a robot id and revoked_at.
func (s *Store) GetRobotByCredentialHash(ctx context.Context, credentialHash string) (uuid.UUID, *time.Time, error) {
	var (
		id        uuid.UUID
		revokedAt *time.Time
	)

	err := s.db.QueryRow(ctx, `
		SELECT id, revoked_at FROM robots WHERE credential_hash = $1
	`, credentialHash).Scan(&id, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, nil, ErrNotFound
		}

		return uuid.Nil, nil, fmt.Errorf("lookup robot: %w", err)
	}

	return id, revokedAt, nil
}

// GetRobotAuth returns revoked_at and endpoints for a robot.
func (s *Store) GetRobotAuth(ctx context.Context, id uuid.UUID) (*time.Time, []string, error) {
	var (
		revokedAt *time.Time
		endpoints []string
	)

	err := s.db.QueryRow(ctx, `
		SELECT revoked_at, endpoints FROM robots WHERE id = $1
	`, id).Scan(&revokedAt, &endpoints)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, ErrNotFound
		}

		return nil, nil, fmt.Errorf("lookup robot: %w", err)
	}

	if endpoints == nil {
		endpoints = []string{}
	}

	return revokedAt, endpoints, nil
}

// IsUniqueViolation reports a Postgres unique constraint error.
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
