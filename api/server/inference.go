package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/secrets"
)

// GetInference returns the current chat, summary and embedding settings.
func (s *Server) GetInference(c fiber.Ctx) error {
	if s.runtime == nil {
		return fiber.NewError(http.StatusInternalServerError, "inference settings are not configured")
	}

	got, err := s.runtime.Settings(c.Context())
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(toAPIInference(got))
}

// PutInference updates chat, summary and embedding settings and optionally each endpoint key.
func (s *Server) PutInference(c fiber.Ctx) error {
	if s.runtime == nil {
		return fiber.NewError(http.StatusInternalServerError, "inference settings are not configured")
	}

	var req apitypes.UpdateInferenceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	update := inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      strings.TrimSpace(req.ChatBaseUrl),
			ChatModel:        strings.TrimSpace(req.ChatModel),
			Vision:           req.Vision,
			EmbeddingBaseURL: strings.TrimSpace(req.EmbeddingBaseUrl),
			EmbeddingModel:   strings.TrimSpace(req.EmbeddingModel),
			SummaryBaseURL:   strings.TrimSpace(req.SummaryBaseUrl),
			SummaryModel:     strings.TrimSpace(req.SummaryModel),
		},
	}
	if req.ChatApiKey != nil {
		update.ChatAPIKey = strings.TrimSpace(*req.ChatApiKey)
	}

	if req.EmbeddingApiKey != nil {
		update.EmbeddingAPIKey = strings.TrimSpace(*req.EmbeddingApiKey)
	}

	if req.SummaryApiKey != nil {
		update.SummaryAPIKey = strings.TrimSpace(*req.SummaryApiKey)
	}

	got, err := s.runtime.Update(c.Context(), update)
	if err != nil {
		if errors.Is(err, secrets.ErrNoKey) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		if isSettingsValidation(err) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	return c.Status(http.StatusOK).JSON(toAPIInference(got))
}

// ListInferenceModels lists models from the configured chat, summary and embedding URLs.
func (s *Server) ListInferenceModels(c fiber.Ctx) error {
	if s.runtime == nil {
		return fiber.NewError(http.StatusInternalServerError, "inference settings are not configured")
	}

	chat, summary, embedding := s.runtime.Models(c.Context())
	if chat == nil {
		chat = []string{}
	}

	if summary == nil {
		summary = []string{}
	}

	if embedding == nil {
		embedding = []string{}
	}

	return c.Status(http.StatusOK).JSON(apitypes.InferenceModels{Chat: chat, Summary: summary, Embedding: embedding})
}

func toAPIInference(got inference.PublicSettings) apitypes.InferenceSettings {
	return apitypes.InferenceSettings{
		ChatBaseUrl:      got.ChatBaseURL,
		ChatModel:        got.ChatModel,
		Vision:           got.Vision,
		EmbeddingBaseUrl: got.EmbeddingBaseURL,
		EmbeddingModel:   got.EmbeddingModel,
		SummaryBaseUrl:   got.SummaryBaseURL,
		SummaryModel:     got.SummaryModel,
		ChatKeySet:       got.ChatKeySet,
		EmbeddingKeySet:  got.EmbeddingKeySet,
		SummaryKeySet:    got.SummaryKeySet,
	}
}

func isSettingsValidation(err error) bool {
	if err == nil {
		return false
	}

	msg := err.Error()

	return strings.Contains(msg, "is required") ||
		strings.Contains(msg, "must be an http") ||
		strings.Contains(msg, "is not a valid URL") ||
		strings.Contains(msg, "must include a host")
}
