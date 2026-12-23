package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// deviceIDKey matches auth.Middleware. The api package does not import auth,
// so the embedded OpenAPI helpers can be used from auth without a cycle.
const deviceIDKey = "device_id"

// RegisterDevice stores the APNs token for the calling device.
func (s *Server) RegisterDevice(c fiber.Ctx) error {
	var req RegisterDeviceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	id, _ := c.Locals(deviceIDKey).(uuid.UUID)
	if id == uuid.Nil {
		return fiber.NewError(http.StatusUnauthorized, "unauthorized")
	}

	if strings.TrimSpace(req.ApnsToken) == "" {
		return fiber.NewError(http.StatusBadRequest, "apns_token is required")
	}

	if err := s.devices.SetAPNsToken(c.Context(), id, req.ApnsToken); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}

		return err
	}

	return c.SendStatus(http.StatusNoContent)
}
