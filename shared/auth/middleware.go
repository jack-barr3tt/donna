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
// recorded on the session for authenticated account calls. A robot JWT may call
// only the operation IDs stored on that robot. River UI requires an account JWT.
func Middleware(svc *Service, requiresAuth func(method, path string) bool, apiPath func(path string) bool, operationID func(method, path string) string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if skipAuth(c, requiresAuth, apiPath) {
			return c.Next()
		}

		token := BearerToken(c.Get("Authorization"))
		if token == "" {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}

		sessionID, err := svc.Authenticate(c.Context(), token)
		if err == nil {
			c.Locals(sessionIDKey, sessionID)
			return c.Next()
		}

		if !errors.Is(err, ErrInvalidToken) {
			return err
		}

		robotID, endpoints, err := svc.AuthenticateRobot(c.Context(), token)
		if err != nil {
			if errors.Is(err, ErrInvalidToken) {
				return fiber.NewError(http.StatusUnauthorized, "unauthorized")
			}

			return err
		}

		id := operationID(c.Method(), c.Path())
		if id == "" || !contains(endpoints, id) {
			return fiber.NewError(http.StatusForbidden, "forbidden")
		}

		c.Locals(robotIDKey, robotID)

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

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}

	return false
}
