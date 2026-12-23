package auth_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

const testSecret = "test-jwt-secret-value-32-bytes!!"
const testPassword = "correct-horse"

func TestSetupOnce(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	required, err := svc.SetupRequired(ctx)
	require.NoError(t, err)
	assert.True(t, required)

	tokens, err := svc.Setup(ctx, testPassword)
	require.NoError(t, err)
	assert.NotEmpty(t, tokens.AccessToken)
	assert.NotEmpty(t, tokens.RefreshToken)
	assert.Equal(t, 900, tokens.ExpiresIn)

	required, err = svc.SetupRequired(ctx)
	require.NoError(t, err)
	assert.False(t, required)

	_, err = svc.Setup(ctx, testPassword)
	require.ErrorIs(t, err, auth.ErrAccountExists)
}

func TestLoginRefreshLogout(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	_, err := svc.Setup(ctx, testPassword)
	require.NoError(t, err)

	_, err = svc.Login(ctx, "wrong-password")
	require.ErrorIs(t, err, auth.ErrInvalidPassword)

	tokens, err := svc.Login(ctx, testPassword)
	require.NoError(t, err)

	_, err = svc.Authenticate(ctx, tokens.AccessToken)
	require.NoError(t, err)

	_, err = svc.Authenticate(ctx, "dn_not_a_jwt")
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	next, err := svc.Refresh(ctx, tokens.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, tokens.RefreshToken, next.RefreshToken)

	_, err = svc.Refresh(ctx, tokens.RefreshToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	_, err = svc.Authenticate(ctx, next.AccessToken)
	require.NoError(t, err)

	require.NoError(t, svc.Logout(ctx, next.RefreshToken))
	_, err = svc.Refresh(ctx, next.RefreshToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
	_, err = svc.Authenticate(ctx, next.AccessToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestExpiredAccessToken(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	tokens, err := svc.Setup(ctx, testPassword)
	require.NoError(t, err)

	_, err = svc.Authenticate(ctx, tokens.AccessToken)
	require.NoError(t, err)

	expired := expiredAccess(t, tokens.AccessToken)
	_, err = svc.Authenticate(ctx, expired)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestMiddleware(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	tokens, err := svc.Setup(ctx, testPassword)
	require.NoError(t, err)

	app := fiber.New()
	app.Use(auth.Middleware(svc, api.RequiresAuth, api.APIPath, api.RobotAPIPath))
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Get("/sync/pull", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"id": auth.SessionID(c).String()})
	})
	app.Get("/settings", func(c fiber.Ctx) error {
		return c.SendString("settings")
	})
	app.Get("/clarifications", func(c fiber.Ctx) error {
		return c.SendString("clarifications")
	})
	app.Post("/auth/login", func(c fiber.Ctx) error {
		return c.SendString("login")
	})

	assert.Equal(t, http.StatusOK, do(t, app, http.MethodGet, "/health", ""))
	assert.Equal(t, http.StatusOK, do(t, app, http.MethodGet, "/settings", ""))
	assert.Equal(t, http.StatusOK, do(t, app, http.MethodGet, "/clarifications", ""))
	assert.Equal(t, http.StatusOK, do(t, app, http.MethodPost, "/auth/login", ""))
	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", ""))
	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", "Bearer nope"))
	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", "Bearer dn_device_api_key"))

	req := httptest.NewRequest(http.MethodGet, "/sync/pull", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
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
	assert.NotEqual(t, uuid.Nil.String(), payload["id"])

	assert.Equal(t, http.StatusUnauthorized, do(t, app, http.MethodGet, "/sync/pull", "Bearer "+expiredAccess(t, tokens.AccessToken)))
}

func TestApplyDevAccountCreatesAndResets(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	require.NoError(t, svc.ApplyDevAccount(ctx, "http://127.0.0.1:8080", ""))
	required, err := svc.SetupRequired(ctx)
	require.NoError(t, err)
	assert.True(t, required)

	require.NoError(t, svc.ApplyDevAccount(ctx, "http://127.0.0.1:8080", "1"))
	_, err = svc.Login(ctx, auth.DevPassword)
	require.NoError(t, err)

	_, err = svc.Setup(ctx, testPassword)
	require.ErrorIs(t, err, auth.ErrAccountExists)

	require.NoError(t, svc.ApplyDevAccount(ctx, "http://localhost:8080", "true"))
	_, err = svc.Login(ctx, auth.DevPassword)
	require.NoError(t, err)
	_, err = svc.Login(ctx, testPassword)
	require.ErrorIs(t, err, auth.ErrInvalidPassword)
}

func TestApplyDevAccountRefusesPublicURL(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	err := svc.ApplyDevAccount(ctx, "https://donna.example.com", "1")
	require.Error(t, err)

	required, err := svc.SetupRequired(ctx)
	require.NoError(t, err)
	assert.True(t, required)
}

func TestRegisterDevice(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	id := uuid.New()

	require.NoError(t, svc.RegisterDevice(ctx, id, "phone", "apns-token"))
	require.NoError(t, svc.RegisterDevice(ctx, id, "phone", "apns-token-2"))
}

func newService(t *testing.T) *auth.Service {
	t.Helper()

	svc, err := auth.New(testdb.Open(t), testSecret)
	require.NoError(t, err)

	return svc
}

func expiredAccess(t *testing.T, access string) string {
	t.Helper()

	parsed, _, err := jwt.NewParser().ParseUnverified(access, jwt.MapClaims{})
	require.NoError(t, err)

	claims, ok := parsed.Claims.(jwt.MapClaims)
	require.True(t, ok)

	claims["exp"] = time.Now().Add(-time.Minute).Unix()
	claims["iat"] = time.Now().Add(-time.Hour).Unix()

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(testSecret))
	require.NoError(t, err)

	return signed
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
