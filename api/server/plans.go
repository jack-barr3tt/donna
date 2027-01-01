package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
)

// ListPlans returns plans that still need a decision.
func (s *Server) ListPlans(c fiber.Ctx) error {
	if s.plans == nil {
		return c.Status(http.StatusOK).JSON([]apitypes.AwaitingPlan{})
	}

	items, err := s.plans.ListAwaiting(c.Context())
	if err != nil {
		return err
	}

	out := make([]apitypes.AwaitingPlan, 0, len(items))
	for _, item := range items {
		plan := toAPIPlan(item.Plan)
		out = append(out, apitypes.AwaitingPlan{
			Calls:        plan.Calls,
			ThreadBody:   item.ThreadBody,
			ThreadId:     plan.ThreadId,
			ThreadStatus: item.ThreadStatus,
			CreatedAt:    plan.CreatedAt,
			Id:           plan.Id,
			MessageId:    plan.MessageId,
			RunId:        plan.RunId,
			Status:       plan.Status,
			Summary:      plan.Summary,
			UpdatedAt:    plan.UpdatedAt,
		})
	}

	return c.Status(http.StatusOK).JSON(out)
}
