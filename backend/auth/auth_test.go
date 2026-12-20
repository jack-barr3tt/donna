package auth_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestCreateLookupAndRevoke(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)

	dev, key, err := store.Create(ctx, "phone")
	if err != nil {
		t.Fatal(err)
	}
	if key == "" || dev.ID == uuid.Nil {
		t.Fatal("expected key and id")
	}

	got, err := store.Lookup(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != dev.ID {
		t.Fatalf("id = %s", got.ID)
	}

	n, err := store.Revoke(ctx, uuid.Nil, "phone")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("revoked = %d", n)
	}
	if _, err := store.Lookup(ctx, key); err == nil {
		t.Fatal("revoked key still looked up")
	}
}

func TestMiddleware(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)
	dev, key, err := store.Create(ctx, "laptop")
	if err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Use(auth.Middleware(store))
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Get("/sync/pull", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"id": auth.DeviceID(c).String()})
	})
	app.Get("/settings", func(c fiber.Ctx) error {
		return c.SendString("settings")
	})
	app.Get("/clarifications", func(c fiber.Ctx) error {
		return c.SendString("clarifications")
	})

	if status := do(t, app, http.MethodGet, "/health", ""); status != http.StatusOK {
		t.Fatalf("health status = %d", status)
	}
	if status := do(t, app, http.MethodGet, "/settings", ""); status != http.StatusOK {
		t.Fatalf("web route status = %d", status)
	}
	if status := do(t, app, http.MethodGet, "/clarifications", ""); status != http.StatusOK {
		t.Fatalf("new web route status = %d", status)
	}
	if status := do(t, app, http.MethodGet, "/sync/pull", ""); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated pull status = %d", status)
	}
	if status := do(t, app, http.MethodGet, "/sync/pull", "Bearer nope"); status != http.StatusUnauthorized {
		t.Fatalf("bad key status = %d", status)
	}

	req := httptest.NewRequest(http.MethodGet, "/sync/pull", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid key status = %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]string
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["id"] != dev.ID.String() {
		t.Fatalf("device id = %s", payload["id"])
	}

	var seen *string
	if err := pool.QueryRow(ctx, `SELECT last_seen_at::text FROM devices WHERE id = $1`, dev.ID).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen == nil {
		t.Fatal("last_seen_at not recorded")
	}

	if _, err := store.Revoke(ctx, dev.ID, ""); err != nil {
		t.Fatal(err)
	}
	if status := do(t, app, http.MethodGet, "/sync/pull", "Bearer "+key); status != http.StatusUnauthorized {
		t.Fatalf("revoked key status = %d", status)
	}
}

func do(t *testing.T, app *fiber.App, method, path, authz string) int {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()
	return resp.StatusCode
}
