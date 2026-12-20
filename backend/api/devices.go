package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/auth"
)

// RegisterDevice stores the APNs token for the calling device.
func (s *Server) RegisterDevice(c fiber.Ctx) error {
	var req RegisterDeviceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}
	id := auth.DeviceID(c)
	if id == uuid.Nil {
		return fiber.NewError(http.StatusUnauthorized, "unauthorized")
	}
	if err := s.devices.SetAPNsToken(c.Context(), id, req.ApnsToken); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}
		if errors.Is(err, auth.ErrEmptyToken) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}
		return err
	}
	return c.SendStatus(http.StatusNoContent)
}
