package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/memory"
)

// ListMemories returns memories for the Memory screen. A query uses the same
// search as memory_search; otherwise every live memory is listed.
func (s *Server) ListMemories(c fiber.Ctx, params ListMemoriesParams) error {
	if s.memory == nil {
		return c.Status(http.StatusOK).JSON(apitypes.MemoryList{
			Memories:          []apitypes.Memory{},
			PinnedTokens:      0,
			PinnedTokenBudget: 0,
		})
	}

	q := memory.Query{}
	if params.Query != nil {
		q.Text = *params.Query
	}

	if params.Confirmed != nil {
		q.Confirmed = params.Confirmed
	}

	var (
		items []memory.Memory
		err   error
	)
	if q.Text != "" {
		items, err = s.memory.Search(c.Context(), q)
	} else {
		items, err = s.memory.List(c.Context(), q)
	}

	if err != nil {
		if errors.Is(err, memory.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	usage, err := s.memory.Usage(c.Context())
	if err != nil {
		return err
	}

	out := make([]apitypes.Memory, 0, len(items))
	for _, item := range items {
		out = append(out, toAPIMemory(item))
	}

	return c.Status(http.StatusOK).JSON(apitypes.MemoryList{
		Memories:          out,
		PinnedTokens:      usage.Tokens,
		PinnedTokenBudget: usage.Budget,
	})
}

// GetMemory returns one memory and its links.
func (s *Server) GetMemory(c fiber.Ctx, id openapi_types.UUID) error {
	if s.memory == nil {
		return fiber.NewError(http.StatusNotFound, "memory not found")
	}

	item, err := s.memory.Get(c.Context(), uuid.UUID(id))
	if err != nil {
		if errors.Is(err, memory.ErrNotFound) {
			return fiber.NewError(http.StatusNotFound, "memory not found")
		}

		return err
	}

	return c.Status(http.StatusOK).JSON(toAPIMemory(item))
}

func toAPIMemory(item memory.Memory) apitypes.Memory {
	linked := make([]apitypes.LinkedMemory, 0, len(item.Linked))
	for _, link := range item.Linked {
		tags := link.Tags
		if tags == nil {
			tags = []string{}
		}

		linked = append(linked, apitypes.LinkedMemory{
			Id:          openapi_types.UUID(link.ID),
			Subject:     link.Subject,
			Content:     link.Content,
			Tags:        tags,
			Pinned:      link.Pinned,
			Confirmed:   link.Confirmed,
			Unconfirmed: !link.Confirmed,
			Relation:    link.Relation,
		})
	}

	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}

	out := apitypes.Memory{
		Id:          openapi_types.UUID(item.ID),
		Subject:     item.Subject,
		Content:     item.Content,
		Tags:        tags,
		Pinned:      item.Pinned,
		Confirmed:   item.Confirmed,
		Unconfirmed: !item.Confirmed,
		Linked:      linked,
		UseCount:    item.UseCount,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
	if item.SourceCaptureID != nil {
		id := openapi_types.UUID(*item.SourceCaptureID)
		out.SourceCaptureId = &id
	}

	if item.LastUsedAt != nil {
		out.LastUsedAt = item.LastUsedAt
	}

	return out
}
