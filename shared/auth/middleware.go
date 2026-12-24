package auth

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

const (
	sessionIDKey = "session_id"
	robotIDKey   = "robot_id"
)

// Middleware authenticates every request except CORS preflight, public OpenAPI
// operations, and the web app's static files and client routes. last_seen_at is
// recorded on the session for authenticated app API calls. Robot routes accept
// only a robot JWT.
func Middleware(svc *Service, requiresAuth func(method, path string) bool, apiPath func(path string) bool, robotPath func(path string) bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		if skipAuth(c, requiresAuth, apiPath) {
			return c.Next()
		}

		token := BearerToken(c.Get("Authorization"))
		if token == "" {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}

		if robotPath(c.Path()) {
			id, err := svc.AuthenticateRobot(c.Context(), token)
			if err != nil {
				if errors.Is(err, ErrInvalidToken) {
					return fiber.NewError(http.StatusUnauthorized, "unauthorized")
				}

				return err
			}

			c.Locals(robotIDKey, id)

			return c.Next()
		}

		id, err := svc.Authenticate(c.Context(), token)
		if err != nil {
			if errors.Is(err, ErrInvalidToken) {
				return fiber.NewError(http.StatusUnauthorized, "unauthorized")
			}

			return err
		}

		c.Locals(sessionIDKey, id)

		return c.Next()
	}
}

// SessionID returns the authenticated session, or uuid.Nil.
func SessionID(c fiber.Ctx) uuid.UUID {
	id, _ := c.Locals(sessionIDKey).(uuid.UUID)
	return id
}

// RobotID returns the authenticated robot, or uuid.Nil.
func RobotID(c fiber.Ctx) uuid.UUID {
	id, _ := c.Locals(robotIDKey).(uuid.UUID)
	return id
}

func skipAuth(c fiber.Ctx, requiresAuth func(method, path string) bool, apiPath func(path string) bool) bool {
	if c.Method() == http.MethodOptions {
		return true
	}

	if (c.Method() == http.MethodGet || c.Method() == http.MethodHead) && !apiPath(c.Path()) {
		return true
	}

	return !requiresAuth(c.Method(), c.Path())
}
