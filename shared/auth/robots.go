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

// CreateRobot stores a named robot and returns the credential once.
func (s *Service) CreateRobot(ctx context.Context, name string, endpoints []string) (CreatedRobot, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CreatedRobot{}, ErrRobotName
	}

	endpoints, err := normalizeEndpoints(endpoints)
	if err != nil {
		return CreatedRobot{}, err
	}

	credential, err := randomToken()
	if err != nil {
		return CreatedRobot{}, err
	}

	robot := Robot{ID: uuid.New(), Name: name, Endpoints: endpoints}

	created, err := s.db.InsertRobot(ctx, robot.ID, robot.Name, hashToken(credential), robot.Endpoints)
	if err != nil {
		return CreatedRobot{}, err
	}

	robot.CreatedAt = created

	return CreatedRobot{Robot: robot, Credential: credential}, nil
}

// UpdateRobot replaces the operation IDs a robot JWT may call.
func (s *Service) UpdateRobot(ctx context.Context, id uuid.UUID, endpoints []string) (Robot, error) {
	endpoints, err := normalizeEndpoints(endpoints)
	if err != nil {
		return Robot{}, err
	}

	n, err := s.db.UpdateRobotEndpoints(ctx, id, endpoints)
	if err != nil {
		return Robot{}, err
	}

	if n == 0 {
		return Robot{}, ErrRobotNotFound
	}

	row, err := s.db.GetRobot(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Robot{}, ErrRobotNotFound
		}

		return Robot{}, err
	}

	return robotFromStore(row), nil
}

// RevokeRobot marks a robot revoked so it cannot get a new JWT.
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

// ExchangeRobotCredential checks a long-lived credential and returns a robot JWT.
func (s *Service) ExchangeRobotCredential(ctx context.Context, credential string) (RobotToken, error) {
	credential = strings.TrimSpace(credential)
	if credential == "" {
		return RobotToken{}, ErrInvalidCredential
	}

	id, revokedAt, err := s.db.GetRobotByCredentialHash(ctx, hashToken(credential))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return RobotToken{}, ErrInvalidCredential
		}

		return RobotToken{}, err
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
func (s *Service) AuthenticateRobot(ctx context.Context, accessToken string) (uuid.UUID, []string, error) {
	robotID, err := s.parseRobot(accessToken)
	if err != nil {
		return uuid.Nil, nil, err
	}

	revokedAt, endpoints, err := s.db.GetRobotAuth(ctx, robotID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return uuid.Nil, nil, ErrInvalidToken
		}

		return uuid.Nil, nil, err
	}

	if revokedAt != nil {
		return uuid.Nil, nil, ErrInvalidToken
	}

	return robotID, endpoints, nil
}

func robotFromStore(row store.Robot) Robot {
	endpoints := row.Endpoints
	if endpoints == nil {
		endpoints = []string{}
	}

	return Robot{ID: row.ID, Name: row.Name, Endpoints: endpoints, CreatedAt: row.CreatedAt}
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
