package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/integrations"
	"github.com/jack-barr3tt/donna/backend/integrations/testint"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestListIntegrations(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	devices := auth.NewStore(pool)
	_, key, err := devices.Create(ctx, "web")
	require.NoError(t, err)

	reg := integrations.NewRegistry()
	require.NoError(t, integrations.RegisterCore(reg))
	in, enabled, err := testint.Open(map[string]any{"enabled": true})
	require.NoError(t, err)
	require.True(t, enabled)
	require.NoError(t, reg.Register(in))
	require.NoError(t, reg.RegisterDisabled("other"))

	app := api.NewApp()
	app.Use(auth.Middleware(devices))
	srv := api.NewServer(nil, devices, nil, nil)
	srv.SetIntegrations(reg)
	api.RegisterHandlers(app, srv)

	unauth := request(t, app, http.MethodGet, "/integrations", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/integrations", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)
	var list []api.IntegrationStatus
	require.NoError(t, json.Unmarshal([]byte(got.Body), &list))
	require.Len(t, list, 2)
	assert.Equal(t, testint.Name, list[0].Name)
	assert.True(t, list[0].Enabled)
	assert.True(t, list[0].Healthy)
	assert.Equal(t, "other", list[1].Name)
	assert.False(t, list[1].Enabled)
	assert.True(t, list[1].Healthy)

	in.SetHealth(errors.New("duck pond unavailable"))
	again := request(t, app, http.MethodGet, "/integrations", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, again.StatusCode, again.Body)
	require.NoError(t, json.Unmarshal([]byte(again.Body), &list))
	require.NotEmpty(t, list)
	assert.False(t, list[0].Healthy)
	require.NotNil(t, list[0].Error)
	assert.Equal(t, "duck pond unavailable", *list[0].Error)
}
