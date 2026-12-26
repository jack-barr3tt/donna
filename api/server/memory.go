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
// search as memory_search without recording a use; otherwise every live memory
// is listed, newest edit first.
func (s *Server) ListMemories(c fiber.Ctx, params ListMemoriesParams) error {
	if s.memory == nil {
		return c.Status(http.StatusOK).JSON(apitypes.MemoryList{
			Memories: []apitypes.Memory{},
		})
	}

	q := memory.Query{}
	if params.Query != nil {
		q.Text = *params.Query
	}

	out := make([]apitypes.Memory, 0)

	if q.Text != "" {
		hits, err := s.memory.Search(c.Context(), q)
		if err != nil {
			if errors.Is(err, memory.ErrInvalid) {
				return fiber.NewError(http.StatusBadRequest, err.Error())
			}

			return err
		}

		for _, hit := range hits {
			out = append(out, toAPIMemory(hit.Memory))
		}
	} else {
		listed, err := s.memory.List(c.Context(), q)
		if err != nil {
			if errors.Is(err, memory.ErrInvalid) {
				return fiber.NewError(http.StatusBadRequest, err.Error())
			}

			return err
		}

		for _, item := range listed {
			out = append(out, toAPIMemory(item))
		}
	}

	return c.Status(http.StatusOK).JSON(apitypes.MemoryList{
		Memories: out,
	})
}

// CreateMemory stores a memory with the same create path as memory_create.
func (s *Server) CreateMemory(c fiber.Ctx) error {
	if s.memory == nil {
		return fiber.NewError(http.StatusInternalServerError, "memory is not configured")
	}

	var req apitypes.CreateMemoryRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	in := memory.CreateInput{Content: req.Content}
	if req.Tags != nil {
		in.Tags = *req.Tags
	}

	force := req.Force != nil && *req.Force

	created, candidates, err := s.memory.CreateChecked(c.Context(), in, force)
	if err != nil {
		if errors.Is(err, memory.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	if len(candidates) > 0 {
		out := make([]apitypes.Memory, 0, len(candidates))
		for _, item := range candidates {
			out = append(out, toAPIMemory(item))
		}

		return c.Status(http.StatusConflict).JSON(apitypes.MemoryCloseMatches{
			Error:      "Matching memories already exist.",
			Candidates: out,
		})
	}

	item, err := s.memory.Get(c.Context(), created.ID)
	if err != nil {
		return err
	}

	return c.Status(http.StatusCreated).JSON(toAPIMemory(item))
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
			Id:       openapi_types.UUID(link.ID),
			LinkId:   openapi_types.UUID(link.LinkID),
			Content:  link.Content,
			Tags:     tags,
			Relation: link.Relation,
			FromId:   openapi_types.UUID(link.FromID),
			ToId:     openapi_types.UUID(link.ToID),
		})
	}

	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}

	out := apitypes.Memory{
		Id:        openapi_types.UUID(item.ID),
		Content:   item.Content,
		Tags:      tags,
		Linked:    linked,
		UseCount:  item.UseCount,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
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
