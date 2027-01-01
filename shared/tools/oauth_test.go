package tools_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

const testPublicURL = "http://127.0.0.1:8080"

func TestOAuthProbeAuthorizeAndList(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{Dynamic: true})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: time.Hour,
	})

	probe, err := cat.Probe(ctx, tools.ProbeInput{URL: httpSrv.URL})
	require.NoError(t, err)
	assert.Equal(t, "oauth", probe.Auth)
	assert.Empty(t, probe.Tools)

	_, err = store.Create(ctx, tools.SaveServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: oauthAllow(),
	})
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	assert.Empty(t, cat.Reader().List())
	assert.False(t, serverNamed(t, cat, testserver.ServerName).Healthy)

	authorizeCatalogue(t, ctx, cat, testserver.ServerName)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)
	assertListed(t, cat, testserver.ServerName)
}

func TestOAuthProbeWhenInitializeSucceeds(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{Dynamic: true})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOpenOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{CallTimeout: 5 * time.Second})
	probe, err := cat.Probe(ctx, tools.ProbeInput{URL: httpSrv.URL})
	require.NoError(t, err)
	assert.Equal(t, "oauth", probe.Auth)
	assert.Empty(t, probe.Tools)
}

func TestOAuthRefreshAndRevokedToken(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{
		Dynamic:   true,
		AccessTTL: time.Second,
	})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
	_, err := store.Create(ctx, tools.SaveServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Tools: oauthAllow(),
	})
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	authorizeCatalogue(t, ctx, cat, testserver.ServerName)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)

	auth.ExpireAccess()

	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"refreshed"}`),
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "refreshed")

	auth.RevokeRefresh()
	auth.ExpireAccess()
	require.Eventually(t, func() bool {
		st := serverNamed(t, cat, testserver.ServerName)
		return !st.Healthy && st.Error != ""
	}, 3*time.Second, 20*time.Millisecond)
	assert.Contains(t, serverNamed(t, cat, testserver.ServerName).Error, "revoked")
}

func TestOAuthRequestsOfflineAccessAndConsent(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{
		Dynamic:         true,
		ScopesSupported: []string{"tools", "offline_access"},
	})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: time.Hour,
	})
	_, err := store.Create(ctx, tools.SaveServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Tools: oauthAllow(),
	})
	require.NoError(t, err)

	authURL, err := cat.StartOAuth(ctx, testserver.ServerName)
	require.NoError(t, err)

	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	assert.Equal(t, "offline", parsed.Query().Get("access_type"))
	assert.Equal(t, "consent", parsed.Query().Get("prompt"))
	assert.Contains(t, strings.Fields(parsed.Query().Get("scope")), "offline_access")
}

func TestOAuthKeepsRefreshTokenWhenOmitted(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{Dynamic: true})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
	_, err := store.Create(ctx, tools.SaveServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Tools: oauthAllow(),
	})
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	authorizeCatalogue(t, ctx, cat, testserver.ServerName)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)

	first, ok, err := store.OAuthTokens(ctx, testserver.ServerName)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotEmpty(t, first.RefreshToken)

	auth.SetOmitRefresh(true)
	authorizeCatalogue(t, ctx, cat, testserver.ServerName)

	kept, ok, err := store.OAuthTokens(ctx, testserver.ServerName)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, first.RefreshToken, kept.RefreshToken)

	auth.ExpireAccess()

	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"kept-refresh"}`),
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "kept-refresh")
}

func TestOAuthRefreshTemporaryFailureKeepsTokens(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{Dynamic: true})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
	_, err := store.Create(ctx, tools.SaveServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Tools: oauthAllow(),
	})
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	authorizeCatalogue(t, ctx, cat, testserver.ServerName)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)

	auth.SetRefreshUnavailable(true)
	auth.ExpireAccess()

	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"retry"}`),
	})
	require.NoError(t, err)
	assert.True(t, res.IsError)
	assert.Contains(t, res.Text, "refresh")

	saved, err := cat.Saved(ctx, testserver.ServerName)
	require.NoError(t, err)
	assert.True(t, saved.TokenSet)

	auth.SetRefreshUnavailable(false)

	require.Eventually(t, func() bool {
		next, callErr := cat.Reader().Call(ctx, tools.Call{
			Server:    testserver.ServerName,
			Tool:      testserver.ToolSearch,
			Arguments: json.RawMessage(`{"name":"retry"}`),
		})

		return callErr == nil && !next.IsError && strings.Contains(next.Text, "retry")
	}, 3*time.Second, 20*time.Millisecond)
}

func TestOAuthPreregisteredClient(t *testing.T) {
	ctx := context.Background()
	redirect := testPublicURL + "/api/tools/oauth/callback"
	auth := testserver.StartAuth(testserver.AuthOptions{
		Clients: map[string]testserver.ClientReg{
			"pond-client": {Secret: "pond-secret", RedirectURIs: []string{redirect}},
		},
	})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: time.Hour,
	})
	_, err := store.Create(ctx, tools.SaveServer{
		Name:         testserver.ServerName,
		URL:          httpSrv.URL,
		Auth:         "oauth",
		ClientID:     "pond-client",
		ClientSecret: "pond-secret",
		Trust:        "trusted",
		Tools:        oauthAllow(),
	})
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	authorizeCatalogue(t, ctx, cat, testserver.ServerName)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)
	assertListed(t, cat, testserver.ServerName)

	saved, err := cat.Saved(ctx, testserver.ServerName)
	require.NoError(t, err)
	assert.True(t, saved.TokenSet)
}

func TestOAuthCIMD(t *testing.T) {
	ctx := context.Background()
	auth := testserver.StartAuth(testserver.AuthOptions{CIMD: true})
	t.Cleanup(auth.Close)

	mcp := testserver.New()
	httpSrv := testserver.StartOAuthMCP(mcp.Handler(), auth)
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{
		PublicURL:      testPublicURL,
		ReconnectEvery: time.Hour,
	})
	_, err := store.Create(ctx, tools.SaveServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Tools: oauthAllow(),
	})
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	authURL, err := cat.StartOAuth(ctx, testserver.ServerName)
	require.NoError(t, err)
	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	assert.Equal(t, testPublicURL+"/api/oauth/client.json", parsed.Query().Get("client_id"))

	authorizeCatalogue(t, ctx, cat, testserver.ServerName)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)
}

func authorizeCatalogue(t *testing.T, ctx context.Context, cat *tools.Catalogue, name string) {
	t.Helper()

	authURL, err := cat.StartOAuth(ctx, name)
	require.NoError(t, err)

	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	assert.Equal(t, "offline", parsed.Query().Get("access_type"))
	assert.Equal(t, "consent", parsed.Query().Get("prompt"))

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(authURL)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, resp.Body)
	require.Equal(t, http.StatusFound, resp.StatusCode)

	loc, err := resp.Location()
	require.NoError(t, err)

	_, err = cat.FinishOAuth(ctx, loc.Query().Get("code"), loc.Query().Get("state"), loc.Query().Get("iss"), "")
	require.NoError(t, err)
}

func oauthAllow() []tools.ToolRecord {
	out := make([]tools.ToolRecord, 0)
	for name, allow := range testserver.AllowList() {
		out = append(out, tools.ToolRecord{
			Name:     name,
			Access:   allow.Access,
			Approval: allow.Approval,
			Enabled:  true,
		})
	}

	return out
}
