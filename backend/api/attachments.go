package api

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/attachments"
)

// PutAttachment streams the request body to object storage.
func (s *Server) PutAttachment(c fiber.Ctx, id AttachmentId, params PutAttachmentParams) error {
	captureID := uuid.UUID(params.XCaptureId)

	contentType := strings.TrimSpace(params.ContentType)
	if contentType == "" {
		return fiber.NewError(http.StatusBadRequest, "content_type is required")
	}

	if media, _, err := mime.ParseMediaType(contentType); err == nil {
		contentType = media
	}

	var body io.Reader
	if stream := c.Request().BodyStream(); stream != nil {
		body = stream
	} else {
		body = bytes.NewReader(c.Body())
	}

	_, err := s.attachments.Upload(c.Context(), uuid.UUID(id), captureID, contentType, body, int64(c.ContentLength()))
	if err != nil {
		switch {
		case errors.Is(err, attachments.ErrNotFound), errors.Is(err, attachments.ErrPurged):
			return fiber.NewError(http.StatusNotFound, "attachment not found")
		case errors.Is(err, attachments.ErrConflict):
			return fiber.NewError(http.StatusConflict, "attachment hash mismatch")
		case errors.Is(err, attachments.ErrTooLarge):
			return fiber.NewError(http.StatusRequestEntityTooLarge, "attachment too large")
		case errors.Is(err, attachments.ErrInvalid):
			return fiber.NewError(http.StatusBadRequest, err.Error())
		default:
			return err
		}
	}

	return c.SendStatus(http.StatusOK)
}

// GetAttachment streams a stored file.
func (s *Server) GetAttachment(c fiber.Ctx, id AttachmentId) error {
	att, f, err := s.attachments.Open(c.Context(), uuid.UUID(id))
	if err != nil {
		if errors.Is(err, attachments.ErrNotFound) {
			return fiber.NewError(http.StatusNotFound, "attachment not found")
		}

		return err
	}

	c.Set(fiber.HeaderContentType, att.ContentType)

	if att.Bytes != nil {
		return c.SendStream(f, int(*att.Bytes))
	}

	return c.SendStream(f)
}
