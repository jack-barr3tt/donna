package api_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestListToolsHealth(t *testing.T) {
	app, key, _, httpSrv := startToolsAPI(t, true)

	unauth := request(t, app, http.MethodGet, "/api/tools", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/api/tools", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var servers []apitypes.ToolServer
	require.NoError(t, json.Unmarshal([]byte(got.Body), &servers))
	require.Len(t, servers, 1)
	assert.Equal(t, testserver.ServerName, servers[0].Name)
	assert.True(t, servers[0].Healthy)
	require.NotNil(t, servers[0].Note)
	assert.Equal(t, testserver.ServerNote, *servers[0].Note)

	names := map[string]apitypes.ToolInfo{}
	for _, tool := range servers[0].Tools {
		names[tool.Name] = tool
	}

	require.Contains(t, names, testserver.ToolSearch)
	assert.Equal(t, apitypes.ToolInfoAccessPure, names[testserver.ToolSearch].Access)
	assert.True(t, names[testserver.ToolSearch].Enabled)
	assert.Equal(t, apitypes.ToolInfoAccessImpure, names[testserver.ToolAdd].Access)
	require.NotNil(t, names[testserver.ToolAdd].Approval)
	assert.Equal(t, apitypes.ToolInfoApprovalManual, *names[testserver.ToolAdd].Approval)
	require.Contains(t, names, testserver.ToolWhisper)
	assert.False(t, names[testserver.ToolWhisper].Enabled)

	httpSrv.Close()
	require.Eventually(t, func() bool {
		listed := request(t, app, http.MethodGet, "/api/tools", "Bearer "+key, nil)
		if listed.StatusCode != http.StatusOK {
			return false
		}

		var body []apitypes.ToolServer
		if err := json.Unmarshal([]byte(listed.Body), &body); err != nil || len(body) != 1 {
			return false
		}

		return !body[0].Healthy && body[0].Error != nil && *body[0].Error != ""
	}, 3*time.Second, 20*time.Millisecond)
}

func TestProbeDoesNotPersist(t *testing.T) {
	app, key, _, httpSrv := startToolsAPI(t, false)

	got := request(t, app, http.MethodPost, "/api/tools/probe", "Bearer "+key, map[string]any{
		"url": httpSrv.URL,
	})
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var probe apitypes.ProbeToolServerResponse
	require.NoError(t, json.Unmarshal([]byte(got.Body), &probe))
	assert.Equal(t, apitypes.ProbeToolServerResponseAuthNone, probe.Auth)

	names := map[string]bool{}
	for _, tool := range probe.Tools {
		names[tool.Name] = true
	}

	assert.True(t, names[testserver.ToolSearch])
	assert.True(t, names[testserver.ToolAdd])
	assert.True(t, names[testserver.ToolWhisper])

	listed := request(t, app, http.MethodGet, "/api/tools", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)

	var servers []apitypes.ToolServer
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &servers))
	assert.Empty(t, servers)
}

func TestSaveBearerServerHidesToken(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	devices, key := testAccount(t, pool)

	srv := testserver.New()
	inner := srv.Handler()
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer duck-pond-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(httpSrv.Close)

	creds, err := tools.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)

	store := tools.NewStore(pool, creds)
	cat := tools.New(tools.Options{
		Store:           store,
		ReconnectEvery:  50 * time.Millisecond,
		PingTimeout:     100 * time.Millisecond,
		ResultMaxTokens: 2000,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { _ = cat.Close() })

	app := api.NewApp()
	app.Use(auth.Middleware(devices, api.RequiresAuth, api.OperationID))
	apiServer := api.NewServer(nil, devices, nil, nil)
	apiServer.SetTools(cat)
	api.RegisterHandlers(app, apiServer)

	token := "duck-pond-token"
	created := request(t, app, http.MethodPost, "/api/tools/servers", "Bearer "+key, map[string]any{
		"name":  testserver.ServerName,
		"url":   httpSrv.URL,
		"auth":  "bearer",
		"token": token,
		"trust": "trusted",
		"note":  testserver.ServerNote,
		"tools": allowPayload(testserver.AllowList()),
	})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)
	assert.NotContains(t, created.Body, token)

	var saved apitypes.SavedToolServer
	require.NoError(t, json.Unmarshal([]byte(created.Body), &saved))
	assert.True(t, saved.TokenSet)
	assert.Equal(t, apitypes.SavedToolServerAuthBearer, saved.Auth)

	got := request(t, app, http.MethodGet, "/api/tools/servers/"+testserver.ServerName, "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)
	assert.NotContains(t, got.Body, token)

	listed := request(t, app, http.MethodGet, "/api/tools", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)
	assert.NotContains(t, listed.Body, token)

	var ciphertext []byte
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT ciphertext FROM tool_credentials WHERE server = $1 AND name = 'token'
	`, testserver.ServerName).Scan(&ciphertext))
	assert.False(t, bytes.Contains(ciphertext, []byte(token)))

	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)

	updated := request(t, app, http.MethodPut, "/api/tools/servers/"+testserver.ServerName, "Bearer "+key, map[string]any{
		"url":   httpSrv.URL,
		"auth":  "bearer",
		"trust": "trusted",
		"note":  testserver.ServerNote,
		"tools": allowPayload(testserver.AllowList()),
	})
	require.Equal(t, http.StatusOK, updated.StatusCode, updated.Body)
	assert.NotContains(t, updated.Body, token)

	deleted := request(t, app, http.MethodDelete, "/api/tools/servers/"+testserver.ServerName, "Bearer "+key, nil)
	require.Equal(t, http.StatusNoContent, deleted.StatusCode, deleted.Body)
	assert.Empty(t, cat.Reader().List())
}

func TestSetToolRuleRejectsPureAndUnknown(t *testing.T) {
	app, key, _, _ := startToolsAPI(t, true)

	pure := request(t, app, http.MethodPut, "/api/tools/"+testserver.ServerName+"/"+testserver.ToolSearch+"/rule", "Bearer "+key, map[string]any{
		"mode": "auto",
	})
	assert.Equal(t, http.StatusBadRequest, pure.StatusCode, pure.Body)

	unknown := request(t, app, http.MethodPut, "/api/tools/"+testserver.ServerName+"/missing_tool/rule", "Bearer "+key, map[string]any{
		"mode": "auto",
	})
	assert.Equal(t, http.StatusBadRequest, unknown.StatusCode, unknown.Body)

	ok := request(t, app, http.MethodPut, "/api/tools/"+testserver.ServerName+"/"+testserver.ToolAdd+"/rule", "Bearer "+key, map[string]any{
		"mode": "auto",
	})
	require.Equal(t, http.StatusNoContent, ok.StatusCode, ok.Body)

	listed := request(t, app, http.MethodGet, "/api/tools", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)

	var servers []apitypes.ToolServer
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &servers))
	require.Len(t, servers, 1)

	var add apitypes.ToolInfo

	for _, tool := range servers[0].Tools {
		if tool.Name == testserver.ToolAdd {
			add = tool
		}
	}

	require.NotNil(t, add.Approval)
	assert.Equal(t, apitypes.ToolInfoApprovalAuto, *add.Approval)
	require.NotNil(t, add.ApprovalSource)
	assert.Equal(t, apitypes.Rule, *add.ApprovalSource)
}

func startToolsAPI(t *testing.T, persist bool) (*fiber.App, string, *tools.Catalogue, *httptest.Server) {
	t.Helper()

	pool := testdb.Open(t)
	ctx := context.Background()
	devices, key := testAccount(t, pool)

	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	creds, err := tools.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)

	store := tools.NewStore(pool, creds)
	if persist {
		_, err := store.Create(ctx, tools.SaveServer{
			Name:  testserver.ServerName,
			URL:   httpSrv.URL,
			Trust: "trusted",
			Note:  testserver.ServerNote,
			Tools: allowRecords(testserver.AllowList()),
		})
		require.NoError(t, err)
	}

	cat := tools.New(tools.Options{
		Store:           store,
		ReconnectEvery:  50 * time.Millisecond,
		PingTimeout:     100 * time.Millisecond,
		ResultMaxTokens: 2000,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { _ = cat.Close() })

	app := api.NewApp()
	app.Use(auth.Middleware(devices, api.RequiresAuth, api.OperationID))
	apiServer := api.NewServer(nil, devices, nil, nil)
	apiServer.SetTools(cat)
	api.RegisterHandlers(app, apiServer)

	return app, key, cat, httpSrv
}

func allowPayload(in map[string]testserver.Allow) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for name, allow := range in {
		item := map[string]any{"name": name, "enabled": true}
		if allow.Access != "" {
			item["access"] = allow.Access
		}

		if allow.Approval != "" {
			item["approval"] = allow.Approval
		}

		out = append(out, item)
	}

	return out
}

func allowRecords(in map[string]testserver.Allow) []tools.ToolRecord {
	out := make([]tools.ToolRecord, 0, len(in))
	for name, allow := range in {
		out = append(out, tools.ToolRecord{
			Name:     name,
			Access:   allow.Access,
			Approval: allow.Approval,
			Enabled:  true,
		})
	}

	return out
}
