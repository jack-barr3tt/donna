package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/backend/api"
)

func TestMountServesIndexAndClientRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Donna</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log('ok')"), 0o600); err != nil {
		t.Fatal(err)
	}

	app := api.NewApp()
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	Mount(app, dir)

	assertBody(t, app, "/", http.StatusOK, "<!doctype html><title>Donna</title>")
	assertBody(t, app, "/settings", http.StatusOK, "<!doctype html><title>Donna</title>")
	assertBody(t, app, "/clarifications", http.StatusOK, "<!doctype html><title>Donna</title>")
	assertBody(t, app, "/assets/app.js", http.StatusOK, "console.log('ok')")
	assertBody(t, app, "/health", http.StatusOK, "ok")

	resp := get(t, app, "/missing.js")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing asset status = %d", resp.StatusCode)
	}
}

func TestFindDistUsesEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DONNA_WEB_DIST", dir)
	if got := FindDist(); got != dir {
		t.Fatalf("FindDist = %q", got)
	}
}

func assertBody(t *testing.T, app *fiber.App, path string, status int, want string) {
	t.Helper()
	resp := get(t, app, path)
	if resp.StatusCode != status {
		t.Fatalf("%s status = %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != want {
		t.Fatalf("%s body = %q", path, body)
	}
}

func get(t *testing.T, app *fiber.App, path string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	})
	return resp
}
