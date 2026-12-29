package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
)

// ListRobots returns robots that have not been revoked, oldest first.
func (s *Service) ListRobots(ctx context.Context) ([]Robot, error) {
	rows, err := s.db.ListRobots(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]Robot, 0, len(rows))
	for _, row := range rows {
		out = append(out, robotFromStore(row))
	}

	return out, nil
}

// CreateRobot stores a named robot and returns the token once.
func (s *Service) CreateRobot(ctx context.Context, name string, endpoints []string, expiry string) (CreatedRobot, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CreatedRobot{}, ErrRobotName
	}

	endpoints, err := normalizeEndpoints(endpoints)
	if err != nil {
		return CreatedRobot{}, err
	}

	now := time.Now()

	expiresAt, err := robotExpiresAt(expiry, now)
	if err != nil {
		return CreatedRobot{}, err
	}

	token, err := randomToken()
	if err != nil {
		return CreatedRobot{}, err
	}

	robot := Robot{ID: uuid.New(), Name: name, Endpoints: endpoints, ExpiresAt: expiresAt}

	created, err := s.db.InsertRobot(ctx, robot.ID, robot.Name, hashToken(token), robot.Endpoints, robot.ExpiresAt)
	if err != nil {
		return CreatedRobot{}, err
	}

	robot.CreatedAt = created

	return CreatedRobot{Robot: robot, Token: token}, nil
}

// RevokeRobot marks a robot revoked so its token stops working.
func (s *Service) RevokeRobot(ctx context.Context, id uuid.UUID) error {
	n, err := s.db.RevokeRobot(ctx, id)
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrRobotNotFound
	}

	return nil
}

// AuthenticateRobot verifies a robot token and that the robot is not revoked or expired.
func (s *Service) AuthenticateRobot(ctx context.Context, token string) (uuid.UUID, []string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return uuid.Nil, nil, ErrInvalidToken
	}

	id, revokedAt, expiresAt, endpoints, err := s.db.GetRobotByCredentialHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return uuid.Nil, nil, ErrInvalidToken
		}

		return uuid.Nil, nil, err
	}

	if revokedAt != nil {
		return uuid.Nil, nil, ErrInvalidToken
	}

	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return uuid.Nil, nil, ErrInvalidToken
	}

	return id, endpoints, nil
}

func robotFromStore(row store.Robot) Robot {
	endpoints := row.Endpoints
	if endpoints == nil {
		endpoints = []string{}
	}

	return Robot{
		ID:        row.ID,
		Name:      row.Name,
		Endpoints: endpoints,
		CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt,
	}
}

func robotExpiresAt(expiry string, now time.Time) (*time.Time, error) {
	var expires time.Time

	switch expiry {
	case RobotExpiry7d:
		expires = now.Add(7 * 24 * time.Hour)
	case RobotExpiry30d:
		expires = now.Add(30 * 24 * time.Hour)
	case RobotExpiry90d:
		expires = now.Add(90 * 24 * time.Hour)
	case RobotExpiry6m:
		expires = now.AddDate(0, 6, 0)
	case RobotExpiryNever:
		return nil, nil
	default:
		return nil, ErrRobotExpiry
	}

	return &expires, nil
}

func normalizeEndpoints(endpoints []string) ([]string, error) {
	if endpoints == nil {
		return []string{}, nil
	}

	seen := make(map[string]struct{}, len(endpoints))
	out := make([]string, 0, len(endpoints))

	for _, raw := range endpoints {
		id := strings.TrimSpace(raw)
		if id == "" {
			return nil, ErrRobotEndpoint
		}

		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		out = append(out, id)
	}

	return out, nil
}
