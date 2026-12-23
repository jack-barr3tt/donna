package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/tools"
	"github.com/jack-barr3tt/donna/backend/tools/testserver"
)

func TestListToolsHealth(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	devices := auth.NewStore(pool)
	_, key, err := devices.Create(ctx, "web")
	require.NoError(t, err)

	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())

	allow := map[string]config.ToolAllow{}
	for name, item := range testserver.AllowList() {
		allow[name] = config.ToolAllow{Access: item.Access, Approval: item.Approval}
	}

	cat := tools.New(tools.Options{
		Servers: map[string]config.ToolServer{
			testserver.ServerName: {
				Enabled:   true,
				Transport: "http",
				URL:       httpSrv.URL,
				Trust:     "trusted",
				Note:      testserver.ServerNote,
				Tools:     allow,
			},
		},
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { _ = cat.Close() })

	app := api.NewApp()
	app.Use(auth.Middleware(devices))
	apiServer := api.NewServer(nil, devices, nil, nil)
	apiServer.SetTools(cat)
	api.RegisterHandlers(app, apiServer)

	unauth := request(t, app, http.MethodGet, "/tools", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/tools", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var servers []api.ToolServer
	require.NoError(t, json.Unmarshal([]byte(got.Body), &servers))
	require.Len(t, servers, 1)
	assert.Equal(t, testserver.ServerName, servers[0].Name)
	assert.True(t, servers[0].Healthy)
	require.NotNil(t, servers[0].Note)
	assert.Equal(t, testserver.ServerNote, *servers[0].Note)

	names := map[string]api.ToolInfo{}
	for _, tool := range servers[0].Tools {
		names[tool.Name] = tool
	}

	require.Contains(t, names, testserver.ToolSearch)
	assert.Equal(t, api.Pure, names[testserver.ToolSearch].Access)
	assert.Equal(t, api.Impure, names[testserver.ToolAdd].Access)
	require.NotNil(t, names[testserver.ToolAdd].Approval)
	assert.Equal(t, api.Manual, *names[testserver.ToolAdd].Approval)
	assert.NotContains(t, names, testserver.ToolWhisper)

	httpSrv.Close()
	require.Eventually(t, func() bool {
		listed := request(t, app, http.MethodGet, "/tools", "Bearer "+key, nil)
		if listed.StatusCode != http.StatusOK {
			return false
		}

		var body []api.ToolServer
		if err := json.Unmarshal([]byte(listed.Body), &body); err != nil || len(body) != 1 {
			return false
		}

		return !body[0].Healthy && body[0].Error != nil && *body[0].Error != ""
	}, 3*time.Second, 20*time.Millisecond)
}
