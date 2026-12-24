package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
)

const defaultBodyLimit = 50 << 20

// NewApp returns a Fiber app whose ErrorHandler writes the OpenAPI Error body.
// Request bodies stream so attachment uploads are not loaded into memory.
func NewApp() *fiber.App {
	return NewAppWithBodyLimit(defaultBodyLimit)
}

// NewAppWithBodyLimit returns a Fiber app with the given request body limit.
func NewAppWithBodyLimit(limit int) *fiber.App {
	if limit <= 0 {
		limit = defaultBodyLimit
	}

	return fiber.New(fiber.Config{
		ErrorHandler:      ErrorHandler,
		StreamRequestBody: true,
		BodyLimit:         limit,
	})
}

// ErrorHandler writes {"error": "..."} for errors returned by handlers and middleware.
func ErrorHandler(c fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	msg := "internal server error"

	var fe *fiber.Error
	if errors.As(err, &fe) && fe != nil {
		code = fe.Code

		msg = strings.TrimSpace(fe.Message)
		if msg == "" {
			msg = http.StatusText(code)
		}
	} else if err != nil {
		slog.Error("request failed", "err", err, "method", c.Method(), "path", c.Path())
	}

	return c.Status(code).JSON(apitypes.Error{Error: msg})
}
