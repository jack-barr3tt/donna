package api_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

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

func TestOAuthAPIHidesSecrets(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	devices, key := testAccount(t, pool)

	authSrv := testserver.StartAuth(testserver.AuthOptions{
		Clients: map[string]testserver.ClientReg{
			"pond-client": {Secret: "pond-secret", RedirectURIs: []string{"http://127.0.0.1:8080/api/tools/oauth/callback"}},
		},
	})
	t.Cleanup(authSrv.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), authSrv)
	t.Cleanup(httpSrv.Close)

	creds, err := tools.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)

	store := tools.NewStore(pool, creds)
	cat := tools.New(tools.Options{
		Store:           store,
		PublicURL:       "http://127.0.0.1:8080",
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

	meta := request(t, app, http.MethodGet, "/api/oauth/client.json", "", nil)
	require.Equal(t, http.StatusOK, meta.StatusCode, meta.Body)
	assert.Contains(t, meta.Body, "http://127.0.0.1:8080/api/oauth/client.json")

	probe := request(t, app, http.MethodPost, "/api/tools/probe", "Bearer "+key, map[string]any{
		"url": httpSrv.URL,
	})
	require.Equal(t, http.StatusOK, probe.StatusCode, probe.Body)

	var probed apitypes.ProbeToolServerResponse
	require.NoError(t, json.Unmarshal([]byte(probe.Body), &probed))
	assert.Equal(t, apitypes.ProbeToolServerResponseAuthOauth, probed.Auth)

	created := request(t, app, http.MethodPost, "/api/tools/servers", "Bearer "+key, map[string]any{
		"name":          testserver.ServerName,
		"url":           httpSrv.URL,
		"auth":          "oauth",
		"client_id":     "pond-client",
		"client_secret": "pond-secret",
		"trust":         "trusted",
		"tools":         allowPayload(testserver.AllowList()),
	})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)
	assert.NotContains(t, created.Body, "pond-secret")

	start := request(t, app, http.MethodGet, "/api/tools/oauth/start?server="+testserver.ServerName, "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, start.StatusCode, start.Body)
	assert.NotContains(t, start.Body, "pond-secret")

	var started apitypes.ToolOAuthStartResponse
	require.NoError(t, json.Unmarshal([]byte(start.Body), &started))
	require.NotEmpty(t, started.AuthorizationUrl)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(started.AuthorizationUrl)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, resp.Body)
	require.Equal(t, http.StatusFound, resp.StatusCode)

	loc, err := resp.Location()
	require.NoError(t, err)

	callback := request(t, app, http.MethodGet, "/api/tools/oauth/callback?"+url.Values{
		"code":  {loc.Query().Get("code")},
		"state": {loc.Query().Get("state")},
		"iss":   {loc.Query().Get("iss")},
	}.Encode(), "", nil)
	require.Equal(t, http.StatusFound, callback.StatusCode, callback.Body)

	got := request(t, app, http.MethodGet, "/api/tools/servers/"+testserver.ServerName, "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)
	assert.NotContains(t, got.Body, "pond-secret")
	assert.NotContains(t, got.Body, "access_token")
	assert.NotContains(t, got.Body, "refresh_token")

	listed := request(t, app, http.MethodGet, "/api/tools", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)
	assert.NotContains(t, listed.Body, "pond-secret")

	var saved apitypes.SavedToolServer
	require.NoError(t, json.Unmarshal([]byte(got.Body), &saved))
	assert.True(t, saved.TokenSet)

	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)
}
