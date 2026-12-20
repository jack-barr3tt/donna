package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/backend/captures"
)

// CreateCapture inserts a capture or returns the existing one for the same ID.
func (s *Server) CreateCapture(c fiber.Ctx) error {
	var req CreateCaptureRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}
	in := captures.CreateInput{
		Source:     req.Source,
		CapturedAt: req.CapturedAt,
		CapturedTZ: req.CapturedTz,
		Trust:      "trusted",
	}
	if req.Id != nil {
		in.ID = uuid.UUID(*req.Id)
	}
	if req.Body != nil {
		in.Body = *req.Body
	}
	if req.Metadata != nil {
		in.Metadata = *req.Metadata
	}
	if req.TranscriptSource != nil {
		src := string(*req.TranscriptSource)
		in.TranscriptSource = &src
	}
	if req.Attachments != nil {
		for _, att := range *req.Attachments {
			item := captures.Attachment{
				Kind:        string(att.Kind),
				ContentType: att.ContentType,
			}
			if att.Id != nil {
				item.ID = uuid.UUID(*att.Id)
			}
			in.Attachments = append(in.Attachments, item)
		}
	}

	cap, created, err := s.captures.Create(c.Context(), in)
	if err != nil {
		if errors.Is(err, captures.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}
		return err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return c.Status(status).JSON(toAPICapture(cap))
}

// GetCapture returns one capture.
func (s *Server) GetCapture(c fiber.Ctx, id CaptureId) error {
	cap, err := s.captures.Get(c.Context(), uuid.UUID(id))
	if err != nil {
		if errors.Is(err, captures.ErrNotFound) {
			return fiber.NewError(http.StatusNotFound, "capture not found")
		}
		return err
	}
	return c.Status(http.StatusOK).JSON(toAPICapture(cap))
}

// RetryCapture requeues a failed capture.
func (s *Server) RetryCapture(c fiber.Ctx, id CaptureId) error {
	cap, err := s.captures.Retry(c.Context(), uuid.UUID(id))
	if err != nil {
		switch {
		case errors.Is(err, captures.ErrNotFound):
			return fiber.NewError(http.StatusNotFound, "capture not found")
		case errors.Is(err, captures.ErrIllegalTransition):
			return fiber.NewError(http.StatusConflict, err.Error())
		default:
			return err
		}
	}
	return c.Status(http.StatusOK).JSON(toAPICapture(cap))
}

func toAPICapture(cap captures.Capture) Capture {
	out := Capture{
		Body:             cap.Body,
		CapturedAt:       cap.CapturedAt,
		CapturedTz:       cap.CapturedTZ,
		CreatedAt:        cap.CreatedAt,
		Id:               openapi_types.UUID(cap.ID),
		Metadata:         cap.Metadata,
		ResolvedAt:       cap.ResolvedAt,
		Source:           cap.Source,
		Status:           string(cap.Status),
		StatusReason:     cap.StatusReason,
		TranscriptSource: cap.TranscriptSource,
		Trust:            cap.Trust,
		UpdatedAt:        cap.UpdatedAt,
	}
	if cap.ParentCaptureID != nil {
		id := openapi_types.UUID(*cap.ParentCaptureID)
		out.ParentCaptureId = &id
	}
	if out.Metadata == nil {
		out.Metadata = map[string]any{}
	}
	return out
}
