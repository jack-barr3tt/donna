package auth

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const deviceIDKey = "device_id"

// Middleware authenticates every request except GET /health and records last_seen_at.
func Middleware(store *Store) fiber.Handler {
	return func(c fiber.Ctx) error {
		if c.Method() == http.MethodGet && c.Path() == "/health" {
			return c.Next()
		}
		token := BearerToken(c.Get("Authorization"))
		if token == "" {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}
		dev, err := store.Lookup(c.Context(), token)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fiber.NewError(http.StatusUnauthorized, "unauthorized")
			}
			return err
		}
		if err := store.Touch(c.Context(), dev.ID); err != nil {
			return err
		}
		c.Locals(deviceIDKey, dev.ID)
		return c.Next()
	}
}

// DeviceID returns the authenticated device, or uuid.Nil.
func DeviceID(c fiber.Ctx) uuid.UUID {
	id, _ := c.Locals(deviceIDKey).(uuid.UUID)
	return id
}
