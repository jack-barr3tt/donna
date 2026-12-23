package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListRobots returns robots that have not been revoked, oldest first.
func (s *Service) ListRobots(ctx context.Context) ([]Robot, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, created_at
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
		if err := rows.Scan(&robot.ID, &robot.Name, &robot.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan robot: %w", err)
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

// CreateRobot stores a named robot and returns the credential once.
func (s *Service) CreateRobot(ctx context.Context, name string) (CreatedRobot, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CreatedRobot{}, ErrRobotName
	}

	credential, err := randomToken()
	if err != nil {
		return CreatedRobot{}, err
	}

	robot := Robot{ID: uuid.New(), Name: name}

	err = s.pool.QueryRow(ctx, `
		INSERT INTO robots (id, name, credential_hash)
		VALUES ($1, $2, $3)
		RETURNING created_at
	`, robot.ID, robot.Name, hashToken(credential)).Scan(&robot.CreatedAt)
	if err != nil {
		return CreatedRobot{}, fmt.Errorf("insert robot: %w", err)
	}

	return CreatedRobot{Robot: robot, Credential: credential}, nil
}

// RevokeRobot marks a robot revoked so it cannot get a new JWT.
func (s *Service) RevokeRobot(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE robots
		SET revoked_at = now()
		WHERE id = $1 AND revoked_at IS NULL
	`, id)
	if err != nil {
		return fmt.Errorf("revoke robot: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrRobotNotFound
	}

	return nil
}

// ExchangeRobotCredential checks a long-lived credential and returns a robot JWT.
func (s *Service) ExchangeRobotCredential(ctx context.Context, credential string) (RobotToken, error) {
	credential = strings.TrimSpace(credential)
	if credential == "" {
		return RobotToken{}, ErrInvalidCredential
	}

	var (
		id        uuid.UUID
		revokedAt *time.Time
	)

	err := s.pool.QueryRow(ctx, `
		SELECT id, revoked_at FROM robots WHERE credential_hash = $1
	`, hashToken(credential)).Scan(&id, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RobotToken{}, ErrInvalidCredential
		}

		return RobotToken{}, fmt.Errorf("lookup robot: %w", err)
	}

	if revokedAt != nil {
		return RobotToken{}, ErrInvalidCredential
	}

	access, err := s.signRobot(id, time.Now())
	if err != nil {
		return RobotToken{}, err
	}

	return RobotToken{AccessToken: access, ExpiresIn: int(s.accessTTL.Seconds())}, nil
}

// AuthenticateRobot verifies a robot JWT and that the robot is not revoked.
func (s *Service) AuthenticateRobot(ctx context.Context, accessToken string) (uuid.UUID, error) {
	robotID, err := s.parseRobot(accessToken)
	if err != nil {
		return uuid.Nil, err
	}

	var revokedAt *time.Time

	err = s.pool.QueryRow(ctx, `
		SELECT revoked_at FROM robots WHERE id = $1
	`, robotID).Scan(&revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrInvalidToken
		}

		return uuid.Nil, fmt.Errorf("lookup robot: %w", err)
	}

	if revokedAt != nil {
		return uuid.Nil, ErrInvalidToken
	}

	return robotID, nil
}
