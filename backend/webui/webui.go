// Package webui serves the built web app from the Go process.
package webui

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"

	"github.com/jack-barr3tt/donna/backend/api"
)

// FindDist returns the directory that holds the production web build.
// DONNA_WEB_DIST wins. Otherwise it looks for web/dist from the working
// directory or its parent, which covers running from the repo root or backend/.
func FindDist() string {
	if dir := os.Getenv("DONNA_WEB_DIST"); dir != "" {
		return dir
	}

	for _, candidate := range []string{"web/dist", filepath.Join("..", "web", "dist")} {
		index := filepath.Join(candidate, "index.html")

		info, err := os.Stat(index)
		if err == nil && !info.IsDir() {
			abs, err := filepath.Abs(candidate)
			if err != nil {
				return candidate
			}

			return abs
		}
	}

	return ""
}

// Mount serves files from dir and falls back to index.html for client routes.
// API paths are left to the handlers registered before this call. A missing
// directory is skipped so the API can run before the web app is built.
func Mount(app *fiber.App, dir string) {
	if dir == "" {
		slog.Info("web app not mounted; build web/ or set DONNA_WEB_DIST")
		return
	}

	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		slog.Info("web app not mounted", "dir", dir, "err", err)
		return
	}

	app.Get("/*", static.New(dir, static.Config{
		Next: func(c fiber.Ctx) bool {
			return api.APIPath(c.Path())
		},
		NotFoundHandler: func(c fiber.Ctx) error {
			if api.APIPath(c.Path()) {
				return fiber.ErrNotFound
			}

			if filepath.Ext(c.Path()) != "" {
				return fiber.ErrNotFound
			}

			return c.Status(fiber.StatusOK).SendFile(index)
		},
	}))
	slog.Info("serving web app", "dir", dir)
}
