// Package api implements the Donna HTTP API handlers.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
)

const healthPingTimeout = 2 * time.Second

// GetHealth reports that the process is up and whether Postgres is reachable.
func (s *Server) GetHealth(c fiber.Ctx) error {
	health := Health{Status: "ok", Database: "ok"}
	if s.db != nil {
		ctx, cancel := context.WithTimeout(c.Context(), healthPingTimeout)
		defer cancel()
		if err := s.db.Ping(ctx); err != nil {
			slog.Error("health database ping failed", "err", err)
			health.Status = "degraded"
			health.Database = "unreachable"
			return c.Status(http.StatusServiceUnavailable).JSON(health)
		}
	}
	return c.Status(http.StatusOK).JSON(health)
}
