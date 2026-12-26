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

// ListActivity returns settled impure calls, newest first.
func (s *Server) ListActivity(c fiber.Ctx) error {
	if s.plans == nil {
		return c.Status(http.StatusOK).JSON([]apitypes.ActivityCall{})
	}

	items, err := s.plans.ListActivity(c.Context())
	if err != nil {
		return err
	}

	out := make([]apitypes.ActivityCall, 0, len(items))
	for _, item := range items {
		call := toAPIToolCall(item.Call)
		out = append(out, apitypes.ActivityCall{
			Arguments:     call.Arguments,
			CaptureBody:   item.CaptureBody,
			CaptureId:     call.CaptureId,
			CaptureStatus: item.CaptureStatus,
			CreatedAt:     call.CreatedAt,
			DecidedAt:     call.DecidedAt,
			DecidedBy:     call.DecidedBy,
			Error:         call.Error,
			ExecutedAt:    call.ExecutedAt,
			Id:            call.Id,
			PlanId:        call.PlanId,
			Position:      call.Position,
			RunId:         call.RunId,
			RejectReason:  call.RejectReason,
			Result:        call.Result,
			Server:        call.Server,
			Status:        call.Status,
			Summary:       call.Summary,
			Tool:          call.Tool,
			UpdatedAt:     call.UpdatedAt,
		})
	}

	return c.Status(http.StatusOK).JSON(out)
}
