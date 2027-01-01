package api_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/api/server/mocks"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/inference"
)

func TestGetHealth(t *testing.T) {
	app := api.NewApp()
	srv := api.NewServer(nil, nil, nil, nil)
	db := mocks.NewPinger(t)
	db.EXPECT().Ping(mock.Anything).Return(nil)
	srv.SetDatabase(db)
	api.RegisterHandlers(app, srv)

	health, status := getHealth(t, app)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "ok", health.Status)
	assert.Equal(t, "ok", health.Database)
	assert.Equal(t, "ok", health.Inference)
	assert.Equal(t, "ok", health.Summary)
	assert.Equal(t, "ok", health.Embedding)
}

func TestGetHealthInferenceUnavailable(t *testing.T) {
	app := api.NewApp()
	srv := api.NewServer(nil, nil, nil, nil)
	db := mocks.NewPinger(t)
	db.EXPECT().Ping(mock.Anything).Return(nil)
	srv.SetDatabase(db)
	srv.SetInference(&inference.FakeChat{ProbeErr: errors.New("down")}, &inference.FakeChat{}, &inference.FakeEmbedding{})
	api.RegisterHandlers(app, srv)

	health, status := getHealth(t, app)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "degraded", health.Status)
	assert.Equal(t, "unavailable", health.Inference)
	assert.Equal(t, "ok", health.Summary)
	assert.Equal(t, "ok", health.Embedding)
}

func TestGetHealthSummaryUnavailable(t *testing.T) {
	app := api.NewApp()
	srv := api.NewServer(nil, nil, nil, nil)
	db := mocks.NewPinger(t)
	db.EXPECT().Ping(mock.Anything).Return(nil)
	srv.SetDatabase(db)
	srv.SetInference(&inference.FakeChat{}, &inference.FakeChat{ProbeErr: errors.New("down")}, &inference.FakeEmbedding{})
	api.RegisterHandlers(app, srv)

	health, status := getHealth(t, app)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "degraded", health.Status)
	assert.Equal(t, "ok", health.Inference)
	assert.Equal(t, "unavailable", health.Summary)
	assert.Equal(t, "ok", health.Embedding)
}

func TestGetHealthDatabaseUnreachable(t *testing.T) {
	app := api.NewApp()
	srv := api.NewServer(nil, nil, nil, nil)
	db := mocks.NewPinger(t)
	db.EXPECT().Ping(mock.Anything).Return(errors.New("dial failed"))
	srv.SetDatabase(db)
	api.RegisterHandlers(app, srv)

	health, status := getHealth(t, app)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, "degraded", health.Status)
	assert.Equal(t, "unreachable", health.Database)
}

func getHealth(t *testing.T, app *fiber.App) (apitypes.Health, int) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, resp.Body.Close())
	})

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var health apitypes.Health
	require.NoError(t, json.Unmarshal(body, &health))

	return health, resp.StatusCode
}
