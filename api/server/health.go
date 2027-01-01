// Package api implements the Donna HTTP API handlers.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
)

const healthPingTimeout = 2 * time.Second

// GetHealth reports that the process is up and whether Postgres is reachable.
func (s *Server) GetHealth(c fiber.Ctx) error {
	health := apitypes.Health{Status: "ok", Database: "ok", Inference: "ok", Summary: "ok", Embedding: "ok"}

	if s.db != nil {
		ctx, cancel := context.WithTimeout(c.Context(), healthPingTimeout)
		defer cancel()

		if err := s.db.Ping(ctx); err != nil {
			slog.Error("health database ping failed", "err", err)

			health.Status = "degraded"
			health.Database = "unreachable"
			health.Inference = probeStatus(c, s.inference)
			health.Summary = probeStatus(c, s.summary)
			health.Embedding = probeStatus(c, s.embedding)

			return c.Status(http.StatusServiceUnavailable).JSON(health)
		}
	}

	health.Inference = probeStatus(c, s.inference)
	health.Summary = probeStatus(c, s.summary)
	health.Embedding = probeStatus(c, s.embedding)

	if health.Inference != "ok" || health.Summary != "ok" || health.Embedding != "ok" {
		health.Status = "degraded"
	}

	return c.Status(http.StatusOK).JSON(health)
}

func probeStatus(c fiber.Ctx, p Availability) string {
	if p == nil {
		return "ok"
	}

	ctx, cancel := context.WithTimeout(c.Context(), healthPingTimeout)
	defer cancel()

	if err := p.Probe(ctx); err != nil {
		return "unavailable"
	}

	return "ok"
}
