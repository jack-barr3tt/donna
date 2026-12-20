package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// NewApp returns a Fiber app whose ErrorHandler writes the OpenAPI Error body.
func NewApp() *fiber.App {
	return fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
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
	return c.Status(code).JSON(Error{Error: msg})
}
