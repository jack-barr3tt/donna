package webui_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/webui"
)

func TestMountServesIndexAndClientRoutes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Donna</title>"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "assets"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log('ok')"), 0o600))

	app := api.NewApp()
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	webui.Mount(app, dir)

	assertBody(t, app, "/", http.StatusOK, "<!doctype html><title>Donna</title>")
	assertBody(t, app, "/settings", http.StatusOK, "<!doctype html><title>Donna</title>")
	assertBody(t, app, "/clarifications", http.StatusOK, "<!doctype html><title>Donna</title>")
	assertBody(t, app, "/assets/app.js", http.StatusOK, "console.log('ok')")
	assertBody(t, app, "/health", http.StatusOK, "ok")

	resp := get(t, app, "/missing.js")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestFindDistUsesEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DONNA_WEB_DIST", dir)
	assert.Equal(t, dir, webui.FindDist())
}

func assertBody(t *testing.T, app *fiber.App, path string, status int, want string) {
	t.Helper()
	resp := get(t, app, path)
	assert.Equal(t, status, resp.StatusCode, path)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, want, string(body), path)
}

func get(t *testing.T, app *fiber.App, path string) *http.Response {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, resp.Body.Close())
	})

	return resp
}
