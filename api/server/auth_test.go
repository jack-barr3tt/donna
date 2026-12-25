package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestAccountAuthAPI(t *testing.T) {
	pool := testdb.Open(t)
	svc, err := auth.New(pool, testJWTSecret)
	require.NoError(t, err)

	app := api.NewApp()
	app.Use(auth.Middleware(svc, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, svc, nil, nil)
	srv.SetAuth(svc)
	api.RegisterHandlers(app, srv)

	status := request(t, app, http.MethodGet, "/api/auth/status", "", nil)
	require.Equal(t, http.StatusOK, status.StatusCode, status.Body)

	var authStatus apitypes.AuthStatus
	require.NoError(t, json.Unmarshal([]byte(status.Body), &authStatus))
	assert.True(t, authStatus.SetupRequired)

	setup := request(t, app, http.MethodPost, "/api/auth/setup", "", map[string]any{"password": testPassword})
	require.Equal(t, http.StatusCreated, setup.StatusCode, setup.Body)

	status = request(t, app, http.MethodGet, "/api/auth/status", "", nil)
	require.Equal(t, http.StatusOK, status.StatusCode, status.Body)
	require.NoError(t, json.Unmarshal([]byte(status.Body), &authStatus))
	assert.False(t, authStatus.SetupRequired)

	var tokens apitypes.TokenResponse
	require.NoError(t, json.Unmarshal([]byte(setup.Body), &tokens))
	assert.NotEmpty(t, tokens.AccessToken)
	assert.NotEmpty(t, tokens.RefreshToken)

	again := request(t, app, http.MethodPost, "/api/auth/setup", "", map[string]any{"password": testPassword})
	assert.Equal(t, http.StatusConflict, again.StatusCode, again.Body)

	assert.Equal(t, http.StatusOK, request(t, app, http.MethodGet, "/api/tools", "Bearer "+tokens.AccessToken, nil).StatusCode)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/tools", "Bearer dn_device_api_key", nil).StatusCode)

	login := request(t, app, http.MethodPost, "/api/auth/login", "", map[string]any{"password": testPassword})
	require.Equal(t, http.StatusOK, login.StatusCode, login.Body)
	require.NoError(t, json.Unmarshal([]byte(login.Body), &tokens))

	refresh := request(t, app, http.MethodPost, "/api/auth/refresh", "", map[string]any{"refresh_token": tokens.RefreshToken})
	require.Equal(t, http.StatusOK, refresh.StatusCode, refresh.Body)

	var next apitypes.TokenResponse
	require.NoError(t, json.Unmarshal([]byte(refresh.Body), &next))
	assert.NotEqual(t, tokens.RefreshToken, next.RefreshToken)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/api/auth/refresh", "", map[string]any{"refresh_token": tokens.RefreshToken}).StatusCode)
	assert.Equal(t, http.StatusOK, request(t, app, http.MethodGet, "/api/tools", "Bearer "+next.AccessToken, nil).StatusCode)

	logout := request(t, app, http.MethodPost, "/api/auth/logout", "", map[string]any{"refresh_token": next.RefreshToken})
	assert.Equal(t, http.StatusNoContent, logout.StatusCode, logout.Body)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/api/auth/refresh", "", map[string]any{"refresh_token": next.RefreshToken}).StatusCode)
}
