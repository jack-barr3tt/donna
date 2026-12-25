package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/followups"
)

// ListFollowups returns scheduled follow-ups by time, then fired and cancelled ones.
func (s *Server) ListFollowups(c fiber.Ctx) error {
	if s.followups == nil {
		return c.Status(http.StatusOK).JSON([]apitypes.Followup{})
	}

	items, err := s.followups.List(c.Context())
	if err != nil {
		return err
	}

	out := make([]apitypes.Followup, 0, len(items))
	for _, item := range items {
		out = append(out, toAPIFollowup(item))
	}

	return c.Status(http.StatusOK).JSON(out)
}

func toAPIFollowup(item followups.Followup) apitypes.Followup {
	out := apitypes.Followup{
		Id:              openapi_types.UUID(item.ID),
		ParentCaptureId: openapi_types.UUID(item.ParentCaptureID),
		CallId:          openapi_types.UUID(item.CallID),
		RunAt:           item.RunAt,
		Instruction:     item.Instruction,
		ChainDepth:      item.ChainDepth,
		Status:          item.Status,
		CreatedAt:       item.CreatedAt,
		UpdatedAt:       item.UpdatedAt,
	}
	if item.CaptureID != nil {
		id := openapi_types.UUID(*item.CaptureID)
		out.CaptureId = &id
	}

	return out
}

func followupsByParent(items []followups.Followup) []apitypes.Followup {
	out := make([]apitypes.Followup, 0, len(items))
	for _, item := range items {
		out = append(out, toAPIFollowup(item))
	}

	return out
}
