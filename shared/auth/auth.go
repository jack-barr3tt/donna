// Package auth creates the account, issues JWTs and refresh tokens, and authenticates HTTP requests.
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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	minPasswordLen = 8
	minSecretLen   = 32
	accessTTL      = 15 * time.Minute
	refreshTTL     = 30 * 24 * time.Hour
	tokenAudience  = "app"
	robotAudience  = "robot"
)

// ErrEmptyToken is returned when an APNs token is blank.
var ErrEmptyToken = errors.New("apns_token is required")

var (
	// ErrAccountExists is returned when setup is called after the account is created.
	ErrAccountExists = errors.New("account already exists")
	// ErrNoAccount is returned when login is called before setup.
	ErrNoAccount = errors.New("account is not set up")
	// ErrInvalidPassword is returned when the password does not match.
	ErrInvalidPassword = errors.New("invalid password")
	// ErrInvalidToken is returned when a refresh token is unknown, expired or revoked.
	ErrInvalidToken = errors.New("invalid refresh token")
	// ErrWeakPassword is returned when the password is too short.
	ErrWeakPassword = errors.New("password must be at least 8 characters")
	// ErrSecret is returned when the JWT signing secret is missing or too short.
	ErrSecret = errors.New("DONNA_JWT_SECRET must be at least 32 bytes")
	// ErrRobotName is returned when a robot name is blank.
	ErrRobotName = errors.New("robot name is required")
	// ErrRobotEndpoint is returned when an operation ID is blank.
	ErrRobotEndpoint = errors.New("robot endpoint is required")
	// ErrRobotNotFound is returned when the robot does not exist or is already revoked.
	ErrRobotNotFound = errors.New("robot not found")
	// ErrInvalidCredential is returned when a robot credential is unknown or revoked.
	ErrInvalidCredential = errors.New("invalid robot credential")
)

// Robot is one automation client. The credential is never stored in this struct after create.
type Robot struct {
	ID        uuid.UUID
	Name      string
	Endpoints []string
	CreatedAt time.Time
}

// CreatedRobot is a newly stored robot and the credential shown once.
type CreatedRobot struct {
	Robot
	Credential string
}

// RobotToken is a short-lived JWT for the main API.
type RobotToken struct {
	AccessToken string
	ExpiresIn   int
}

// Tokens is an access JWT and the refresh token that can replace it.
type Tokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
}

// Service stores the account, sessions and devices, and signs access JWTs.
type Service struct {
	db         *store.Store
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// New returns a Service that signs JWTs with secret.
func New(pool *pgxpool.Pool, secret string) (*Service, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) < minSecretLen {
		return nil, ErrSecret
	}

	return &Service{
		db:         store.New(pool),
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}, nil
}

// SetupRequired reports whether the one account still needs to be created.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	exists, err := s.db.AccountExists(ctx)
	if err != nil {
		return false, err
	}

	return !exists, nil
}

// Setup creates the one account and returns the first token pair.
func (s *Service) Setup(ctx context.Context, password string) (Tokens, error) {
	hash, err := hashPassword(password)
	if err != nil {
		return Tokens{}, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Tokens{}, fmt.Errorf("begin setup: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.db.Using(tx)
	if err := st.InsertAccount(ctx, uuid.New(), hash); err != nil {
		if store.IsUniqueViolation(err) {
			return Tokens{}, ErrAccountExists
		}

		return Tokens{}, err
	}

	tokens, err := s.insertSession(ctx, st)
	if err != nil {
		return Tokens{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, fmt.Errorf("commit setup: %w", err)
	}

	return tokens, nil
}

// Login checks the password and returns a new token pair.
func (s *Service) Login(ctx context.Context, password string) (Tokens, error) {
	hash, err := s.db.AccountPasswordHash(ctx)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Tokens{}, ErrNoAccount
		}

		return Tokens{}, err
	}

	if err := verifyPassword(hash, password); err != nil {
		return Tokens{}, ErrInvalidPassword
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Tokens{}, fmt.Errorf("begin login: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tokens, err := s.insertSession(ctx, s.db.Using(tx))
	if err != nil {
		return Tokens{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, fmt.Errorf("commit login: %w", err)
	}

	return tokens, nil
}

// Refresh rotates the refresh token and returns a new pair. The previous refresh token stops working.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return Tokens{}, ErrInvalidToken
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Tokens{}, fmt.Errorf("begin refresh: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.db.Using(tx)

	sess, err := st.GetSessionByRefreshHash(ctx, hashToken(refreshToken))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Tokens{}, ErrInvalidToken
		}

		return Tokens{}, err
	}

	now := time.Now()
	if sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
		return Tokens{}, ErrInvalidToken
	}

	tokens, refreshHash, err := s.issueTokens(sess.ID, now)
	if err != nil {
		return Tokens{}, err
	}

	if err := st.RotateSession(ctx, sess.ID, refreshHash, now.Add(s.refreshTTL), now); err != nil {
		return Tokens{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, fmt.Errorf("commit refresh: %w", err)
	}

	return tokens, nil
}

// Logout revokes the session for refreshToken.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return ErrInvalidToken
	}

	n, err := s.db.RevokeSessionByRefreshHash(ctx, hashToken(refreshToken))
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrInvalidToken
	}

	return nil
}

// Authenticate verifies an access JWT and that its session is still active.
func (s *Service) Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error) {
	sessionID, err := s.parseAccess(accessToken)
	if err != nil {
		return uuid.Nil, err
	}

	sess, err := s.db.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return uuid.Nil, ErrInvalidToken
		}

		return uuid.Nil, err
	}

	if sess.RevokedAt != nil || !sess.ExpiresAt.After(time.Now()) {
		return uuid.Nil, ErrInvalidToken
	}

	if err := s.db.TouchSession(ctx, sessionID); err != nil {
		return uuid.Nil, err
	}

	return sessionID, nil
}

// RegisterDevice stores the APNs token for a device, creating the row if needed.
func (s *Service) RegisterDevice(ctx context.Context, id uuid.UUID, name, token string) error {
	name = strings.TrimSpace(name)
	token = strings.TrimSpace(token)

	if id == uuid.Nil {
		return fmt.Errorf("device id is required")
	}

	if name == "" {
		return fmt.Errorf("device name is required")
	}

	if token == "" {
		return ErrEmptyToken
	}

	return s.db.UpsertDevice(ctx, id, name, token)
}

// BearerToken extracts a bearer token from an Authorization header.
func BearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}

	return strings.TrimSpace(header[len(prefix):])
}

func (s *Service) insertSession(ctx context.Context, st *store.Store) (Tokens, error) {
	id := uuid.New()
	now := time.Now()

	tokens, refreshHash, err := s.issueTokens(id, now)
	if err != nil {
		return Tokens{}, err
	}

	if err := st.InsertSession(ctx, id, refreshHash, now.Add(s.refreshTTL), now); err != nil {
		return Tokens{}, err
	}

	return tokens, nil
}

func (s *Service) issueTokens(sessionID uuid.UUID, now time.Time) (Tokens, string, error) {
	access, err := s.signAccess(sessionID, now)
	if err != nil {
		return Tokens{}, "", err
	}

	refresh, err := randomToken()
	if err != nil {
		return Tokens{}, "", err
	}

	return Tokens{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int(s.accessTTL.Seconds()),
	}, hashToken(refresh), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}

	return hex.EncodeToString(raw), nil
}

func isUniqueViolation(err error) bool {
	return store.IsUniqueViolation(err)
}
