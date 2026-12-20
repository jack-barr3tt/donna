// Package api implements the Donna HTTP API handlers.
package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
)

// GetHealth reports that the process is up. Later tickets add dependency checks.
func (s *Server) GetHealth(c fiber.Ctx) error {
	return c.Status(http.StatusOK).JSON(Health{Status: "ok"})
}
