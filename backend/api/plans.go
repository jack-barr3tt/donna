package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
)

// ListPlans returns plans that still need a decision.
func (s *Server) ListPlans(c fiber.Ctx) error {
	if s.plans == nil {
		return c.Status(http.StatusOK).JSON([]AwaitingPlan{})
	}

	items, err := s.plans.ListAwaiting(c.Context())
	if err != nil {
		return err
	}

	out := make([]AwaitingPlan, 0, len(items))
	for _, item := range items {
		plan := toAPIPlan(item.Plan)
		out = append(out, AwaitingPlan{
			Calls:         plan.Calls,
			CaptureBody:   item.CaptureBody,
			CaptureId:     plan.CaptureId,
			CaptureStatus: item.CaptureStatus,
			CreatedAt:     plan.CreatedAt,
			Id:            plan.Id,
			RunId:         plan.RunId,
			Status:        plan.Status,
			Summary:       plan.Summary,
			UpdatedAt:     plan.UpdatedAt,
		})
	}

	return c.Status(http.StatusOK).JSON(out)
}
