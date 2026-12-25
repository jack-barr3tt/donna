package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
)

// RegisterDevice stores the APNs token for a device.
func (s *Server) RegisterDevice(c fiber.Ctx) error {
	var req apitypes.RegisterDeviceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	id := uuid.UUID(req.Id)
	if id == uuid.Nil {
		return fiber.NewError(http.StatusBadRequest, "device id is required")
	}

	if strings.TrimSpace(req.Name) == "" {
		return fiber.NewError(http.StatusBadRequest, "device name is required")
	}

	if strings.TrimSpace(req.ApnsToken) == "" {
		return fiber.NewError(http.StatusBadRequest, "apns_token is required")
	}

	if err := s.devices.RegisterDevice(c.Context(), id, req.Name, req.ApnsToken); err != nil {
		if errors.Is(err, auth.ErrEmptyToken) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	return c.SendStatus(http.StatusNoContent)
}
