package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/robotapi"
)

// ExchangeRobotToken checks a robot credential and returns a robot JWT.
func (s *Server) ExchangeRobotToken(c fiber.Ctx) error {
	var req robotapi.RobotCredentialRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	token, err := s.robots.ExchangeRobotCredential(c.Context(), req.Credential)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredential) {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}

		return err
	}

	return c.JSON(robotapi.RobotTokenResponse{
		AccessToken: token.AccessToken,
		ExpiresIn:   token.ExpiresIn,
	})
}

// CreateRobotCapture creates an untrusted capture with source api.
func (s *Server) CreateRobotCapture(c fiber.Ctx) error {
	var req robotapi.CreateRobotCaptureRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	body := strings.TrimSpace(req.Body)
	if body == "" {
		return fiber.NewError(http.StatusBadRequest, "body is required")
	}

	capturedAt := time.Now().UTC()
	if req.CapturedAt != nil {
		capturedAt = req.CapturedAt.UTC()
	}

	capturedTZ := "UTC"
	if req.CapturedTz != nil && strings.TrimSpace(*req.CapturedTz) != "" {
		capturedTZ = strings.TrimSpace(*req.CapturedTz)
	}

	meta := map[string]any{}

	if req.Metadata != nil {
		for k, v := range *req.Metadata {
			meta[k] = v
		}
	}

	robotID := auth.RobotID(c)
	if robotID != uuid.Nil {
		meta["robot_id"] = robotID.String()
	}

	cap, _, err := s.captures.Create(c.Context(), captures.CreateInput{
		Source:     "api",
		Body:       body,
		CapturedAt: capturedAt,
		CapturedTZ: capturedTZ,
		Metadata:   meta,
		Trust:      "untrusted",
	})
	if err != nil {
		if errors.Is(err, captures.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	return c.Status(http.StatusCreated).JSON(toRobotCapture(cap))
}

// GetRobotCapture returns the status of a capture created through the robot API.
func (s *Server) GetRobotCapture(c fiber.Ctx, id openapi_types.UUID) error {
	cap, err := s.captures.Get(c.Context(), uuid.UUID(id))
	if err != nil {
		if errors.Is(err, captures.ErrNotFound) {
			return fiber.NewError(http.StatusNotFound, "capture not found")
		}

		return err
	}

	if cap.Source != "api" {
		return fiber.NewError(http.StatusNotFound, "capture not found")
	}

	return c.Status(http.StatusOK).JSON(toRobotCapture(cap))
}

func toRobotCapture(cap captures.Capture) robotapi.RobotCapture {
	meta := cap.Metadata
	if meta == nil {
		meta = map[string]any{}
	}

	return robotapi.RobotCapture{
		Body:         cap.Body,
		CapturedAt:   cap.CapturedAt,
		CapturedTz:   cap.CapturedTZ,
		Id:           openapi_types.UUID(cap.ID),
		Metadata:     meta,
		Source:       cap.Source,
		Status:       string(cap.Status),
		StatusReason: cap.StatusReason,
		Trust:        cap.Trust,
	}
}
