package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/followups"
	"github.com/jack-barr3tt/donna/shared/store"
)

// ListFollowups returns scheduled follow-ups by time, then fired and cancelled ones.
func (s *Server) ListFollowups(c fiber.Ctx, params ListFollowupsParams) error {
	limit, err := parseListLimit(params.Limit)
	if err != nil {
		return err
	}

	after, err := listCursor[store.FollowupAfter](params.Cursor)
	if err != nil {
		return err
	}

	if s.followups == nil {
		return c.Status(http.StatusOK).JSON(apitypes.FollowupList{
			Followups: []apitypes.Followup{},
			Total:     0,
		})
	}

	items, err := s.followups.List(c.Context(), limit+1, after)
	if err != nil {
		return err
	}

	total, err := s.followups.Count(c.Context())
	if err != nil {
		return err
	}

	items, cursor, err := pageAfter(items, limit, func(item followups.Followup) any {
		return store.FollowupAfter{Scheduled: item.Status == "scheduled", RunAt: item.RunAt, ID: item.ID}
	})
	if err != nil {
		return err
	}

	out := make([]apitypes.Followup, 0, len(items))
	for _, item := range items {
		out = append(out, toAPIFollowup(item))
	}

	return c.Status(http.StatusOK).JSON(apitypes.FollowupList{
		Followups: out,
		Total:     total,
		Cursor:    cursor,
	})
}

func toAPIFollowup(item followups.Followup) apitypes.Followup {
	out := apitypes.Followup{
		Id:             openapi_types.UUID(item.ID),
		ParentThreadId: openapi_types.UUID(item.ParentThreadID),
		CallId:         openapi_types.UUID(item.CallID),
		RunAt:          item.RunAt,
		Instruction:    item.Instruction,
		ChainDepth:     item.ChainDepth,
		Status:         item.Status,
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
	if item.ThreadID != nil {
		id := openapi_types.UUID(*item.ThreadID)
		out.ThreadId = &id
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
