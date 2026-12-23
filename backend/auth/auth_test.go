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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestCreateLookupAndRevoke(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)

	dev, key, err := store.Create(ctx, "phone")
	require.NoError(t, err)
	assert.NotEmpty(t, key)
	assert.NotEqual(t, uuid.Nil, dev.ID)

	got, err := store.Lookup(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, dev.ID, got.ID)

	n, err := store.Revoke(ctx, uuid.Nil, "phone")
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)

	_, err = store.Lookup(ctx, key)
	require.Error(t, err)
}

func TestMiddleware(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)
	dev, key, err := store.Create(ctx, "laptop")
	require.NoError(t, err)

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

	assert.Equal(t, http.StatusOK, do(t, app, http.MethodGet, "/health", ""))
	assert.Equal(t, http.StatusOK, do(t, app, http.MethodGet, "/settings", ""))
	assert.Equal(t, http.StatusOK, do(t, app, http.MethodGet, "/clarifications", ""))
	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", ""))
	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", "Bearer nope"))

	req := httptest.NewRequest(http.MethodGet, "/sync/pull", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, resp.Body.Close())
	})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var payload map[string]string
	require.NoError(t, json.Unmarshal(body, &payload))
	assert.Equal(t, dev.ID.String(), payload["id"])

	var seen *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT last_seen_at::text FROM devices WHERE id = $1`, dev.ID).Scan(&seen))
	require.NotNil(t, seen)

	_, err = store.Revoke(ctx, dev.ID, "")
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", "Bearer "+key))
}

func do(t *testing.T, app *fiber.App, method, path, authz string) int {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}

	resp, err := app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, resp.Body.Close())
	})

	return resp.StatusCode
}
