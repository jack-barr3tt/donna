package tools_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/tools"
	"github.com/jack-barr3tt/donna/backend/tools/testserver"
)

func TestMain(m *testing.M) {
	if os.Getenv("DONNA_MCP_TEST_STDIO") == "1" {
		if err := testserver.RunStdio(); err != nil {
			os.Exit(1)
		}

		os.Exit(0)
	}

	os.Exit(m.Run())
}

func TestAllowListOverHTTPStdioAndInProcess(t *testing.T) {
	ctx := context.Background()

	t.Run("http", func(t *testing.T) {
		srv := testserver.New()
		httpSrv := httptest.NewServer(srv.Handler())
		t.Cleanup(httpSrv.Close)
		cat := startExternal(t, ctx, config.ToolServer{
			Enabled:   true,
			Transport: "http",
			URL:       httpSrv.URL,
			Trust:     "trusted",
			Note:      testserver.ServerNote,
			Tools:     allowConfig(testserver.AllowList()),
		})
		assertListed(t, cat, testserver.ServerName)
	})

	t.Run("stdio", func(t *testing.T) {
		cat := startExternal(t, ctx, config.ToolServer{
			Enabled:   true,
			Transport: "stdio",
			Command:   os.Args[0],
			Trust:     "trusted",
			Tools:     allowConfig(testserver.AllowList()),
		})
		assertListed(t, cat, testserver.ServerName)
	})

	t.Run("inprocess", func(t *testing.T) {
		srv := testserver.New()
		cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
		require.NoError(t, cat.RegisterOwn(tools.OwnServer{
			Name:  testserver.ServerName,
			Trust: "trusted",
			Note:  testserver.ServerNote,
			Tools: ownAllow(testserver.AllowList()),
			MCP:   srv.MCP(),
		}))
		require.NoError(t, cat.Start(ctx))
		t.Cleanup(func() { require.NoError(t, cat.Close()) })
		assertListed(t, cat, testserver.ServerName)
	})
}

func TestReaderRefusesImpureAndMissingAccess(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := allowConfig(testserver.AllowList())
	allow[testserver.ToolSearch] = config.ToolAllow{}
	cat := startExternal(t, ctx, config.ToolServer{
		Enabled:   true,
		Transport: "http",
		URL:       httpSrv.URL,
		Trust:     "trusted",
		Tools:     allow,
	})

	listed := map[string]tools.Tool{}
	for _, tool := range cat.Reader().List() {
		listed[tool.Name] = tool
	}

	require.Contains(t, listed, testserver.ToolSearch)
	assert.Equal(t, tools.AccessImpure, listed[testserver.ToolSearch].Access)

	_, err := cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolAdd,
		Arguments: json.RawMessage(`{"name":"nope"}`),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, tools.ErrImpure)

	_, err = cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"hello"}`),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, tools.ErrImpure)

	_, err = cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolCount,
		Arguments: json.RawMessage(`{}`),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, tools.ErrPure)
}

func TestTimeoutUnknownAndRefusedNeverSent(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := allowConfig(testserver.AllowList())
	allow[testserver.ToolWait] = config.ToolAllow{Access: "impure", Approval: "manual"}
	cat := tools.New(tools.Options{
		Servers: map[string]config.ToolServer{
			testserver.ServerName: {
				Enabled:   true,
				Transport: "http",
				URL:       httpSrv.URL,
				Trust:     "trusted",
				Tools:     allow,
			},
		},
		CallTimeout:     200 * time.Millisecond,
		ReconnectEvery:  time.Hour,
		ResultMaxTokens: 2000,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	_, err := cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolWait,
		Arguments: json.RawMessage(`{}`),
	})
	require.Error(t, err)

	var callErr *tools.CallError
	require.ErrorAs(t, err, &callErr)
	assert.Equal(t, tools.FailureUnknown, callErr.Kind)

	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	refusedURL := closed.URL
	closed.Close()

	down := tools.New(tools.Options{
		Servers: map[string]config.ToolServer{
			testserver.ServerName: {
				Enabled:   true,
				Transport: "http",
				URL:       refusedURL,
				Trust:     "trusted",
				Tools: map[string]config.ToolAllow{
					testserver.ToolAdd: {Access: "impure"},
				},
			},
		},
		ReconnectEvery: time.Hour,
	})
	require.NoError(t, down.Start(ctx))
	t.Cleanup(func() { require.NoError(t, down.Close()) })

	_, err = down.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolAdd,
		Arguments: json.RawMessage(`{"name":"x"}`),
	})
	require.Error(t, err)
	require.ErrorAs(t, err, &callErr)
	assert.Equal(t, tools.FailureNeverSent, callErr.Kind)
}

func TestMetaReachesOwnServerOnly(t *testing.T) {
	ctx := context.Background()
	own := testserver.New()
	ext := testserver.New()
	httpSrv := httptest.NewServer(ext.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{
		Servers: map[string]config.ToolServer{
			"ext": {
				Enabled:   true,
				Transport: "http",
				URL:       httpSrv.URL,
				Trust:     "trusted",
				Tools:     allowConfig(testserver.AllowList()),
			},
		},
		ReconnectEvery: time.Hour,
	})
	require.NoError(t, cat.RegisterOwn(tools.OwnServer{
		Name:  "own",
		Trust: "trusted",
		Tools: ownAllow(testserver.AllowList()),
		MCP:   own.MCP(),
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	callCtx := tools.CallContext{
		CaptureID: "cap-1",
		CallID:    "call-1",
		Approved:  true,
		Trust:     tools.TrustTrusted,
		URLs:      []string{"https://example.com/a"},
	}
	_, err := cat.Reader().Call(ctx, tools.Call{
		Server:    "own",
		Tool:      testserver.ToolMeta,
		Arguments: json.RawMessage(`{}`),
		Context:   callCtx,
	})
	require.NoError(t, err)

	got := own.LastMeta()
	require.NotNil(t, got)
	assert.Equal(t, "cap-1", got["donna/capture_id"])
	assert.Equal(t, "call-1", got["donna/call_id"])
	assert.Equal(t, true, got["donna/approved"])

	_, err = cat.Reader().Call(ctx, tools.Call{
		Server:    "ext",
		Tool:      testserver.ToolMeta,
		Arguments: json.RawMessage(`{}`),
		Context:   callCtx,
	})
	require.NoError(t, err)

	extMeta := ext.LastMeta()
	assert.NotContains(t, extMeta, "donna/capture_id")
	assert.NotContains(t, extMeta, "donna/call_id")
}

func TestHealthRecoverySameAddress(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	ln := httptest.NewServer(srv.Handler())
	url := ln.URL

	cat := tools.New(tools.Options{
		Servers: map[string]config.ToolServer{
			testserver.ServerName: {
				Enabled:   true,
				Transport: "http",
				URL:       url,
				Trust:     "trusted",
				Tools:     allowConfig(testserver.AllowList()),
			},
		},
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { _ = cat.Close() })
	require.NotEmpty(t, cat.Reader().List())

	ln.Close()
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) == 0
	}, 3*time.Second, 20*time.Millisecond)
	assert.False(t, serverNamed(t, cat, testserver.ServerName).Healthy)

	recovered := httptest.NewUnstartedServer(srv.Handler())
	require.NoError(t, recovered.Listener.Close())
	recovered.Listener = listenSame(t, url)
	recovered.Start()
	t.Cleanup(recovered.Close)

	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0 && serverNamed(t, cat, testserver.ServerName).Healthy
	}, 3*time.Second, 20*time.Millisecond)
}

func TestMissingListedToolMarksUnhealthy(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := allowConfig(testserver.AllowList())
	allow["does_not_exist"] = config.ToolAllow{Access: "pure"}
	cat := tools.New(tools.Options{
		Servers: map[string]config.ToolServer{
			testserver.ServerName: {
				Enabled:   true,
				Transport: "http",
				URL:       httpSrv.URL,
				Tools:     allow,
			},
		},
		ReconnectEvery: time.Hour,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	assert.Empty(t, cat.Reader().List())
	st := serverNamed(t, cat, testserver.ServerName)
	assert.False(t, st.Healthy)
	assert.Contains(t, st.Error, "does_not_exist")
}

func TestBearerAuthAndResultTrust(t *testing.T) {
	ctx := context.Background()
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
	t.Setenv("DUCK_POND_MCP_TOKEN", "duck-pond-token")

	cat := startExternal(t, ctx, config.ToolServer{
		Enabled:   true,
		Transport: "http",
		URL:       httpSrv.URL,
		Auth:      config.ToolAuth{Type: "bearer", TokenEnv: "DUCK_POND_MCP_TOKEN"},
		Trust:     "trusted",
		Tools:     allowConfig(testserver.AllowList()),
	})

	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"hello"}`),
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "hello")
	assert.Equal(t, tools.TrustTrusted, res.Trust)

	own := testserver.New()
	ownCat := tools.New(tools.Options{ReconnectEvery: time.Hour})
	require.NoError(t, ownCat.RegisterOwn(tools.OwnServer{
		Name:  testserver.ServerName,
		Trust: "trusted",
		Tools: ownAllow(testserver.AllowList()),
		MCP:   own.MCP(),
	}))
	require.NoError(t, ownCat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, ownCat.Close()) })

	res, err = ownCat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSighting,
		Arguments: json.RawMessage(`{"name":"clip"}`),
	})
	require.NoError(t, err)
	assert.Equal(t, tools.TrustUntrusted, res.Trust)
}

func TestConcurrentImpureCallsStayHealthy(t *testing.T) {
	ctx := context.Background()
	pond := testserver.New()
	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 20 * time.Millisecond})
	require.NoError(t, cat.RegisterOwn(tools.OwnServer{
		Name:  testserver.ServerName,
		Trust: "trusted",
		Tools: ownAllow(testserver.AllowList()),
		MCP:   pond.MCP(),
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		errCh := make(chan error, 3)

		for _, name := range []string{"Ada", "Bea", "Cyd"} {
			go func(name string) {
				_, err := cat.Executor().Call(ctx, tools.Call{
					Server:    testserver.ServerName,
					Tool:      testserver.ToolAdd,
					Arguments: json.RawMessage(`{"name":"` + name + `"}`),
				})
				errCh <- err
			}(name)
		}

		for i := 0; i < 3; i++ {
			require.NoError(t, <-errCh)
		}
	}

	assert.True(t, serverNamed(t, cat, testserver.ServerName).Healthy)
	assert.GreaterOrEqual(t, len(pond.Ducks()), 3)
}

func TestPureCallFailureBecomesResult(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)
	cat := startExternal(t, ctx, config.ToolServer{
		Enabled:   true,
		Transport: "http",
		URL:       httpSrv.URL,
		Trust:     "trusted",
		Tools:     allowConfig(testserver.AllowList()),
	})
	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolCount,
		Arguments: json.RawMessage(`{}`),
	})
	require.NoError(t, err)
	assert.True(t, res.IsError)
	assert.Contains(t, res.Text, "the pond has no ducks")
}

func TestExecutorToolError(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := allowConfig(testserver.AllowList())
	allow[testserver.ToolCount] = config.ToolAllow{Access: "impure"}
	cat := startExternal(t, ctx, config.ToolServer{
		Enabled:   true,
		Transport: "http",
		URL:       httpSrv.URL,
		Trust:     "trusted",
		Tools:     allow,
	})
	_, err := cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolCount,
		Arguments: json.RawMessage(`{}`),
	})
	require.Error(t, err)

	var callErr *tools.CallError
	require.ErrorAs(t, err, &callErr)
	assert.Equal(t, tools.FailureTool, callErr.Kind)
}

func startExternal(t *testing.T, ctx context.Context, server config.ToolServer) *tools.Catalogue {
	t.Helper()

	if server.Transport == "stdio" {
		t.Setenv("DONNA_MCP_TEST_STDIO", "1")
	}

	cat := tools.New(tools.Options{
		Servers:         map[string]config.ToolServer{testserver.ServerName: server},
		ResultMaxTokens: 2000,
		ReconnectEvery:  time.Hour,
	})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	require.NotEmpty(t, cat.Reader().List(), serverNamed(t, cat, testserver.ServerName).Error)

	return cat
}

func assertListed(t *testing.T, cat *tools.Catalogue, server string) {
	t.Helper()

	got := map[string]tools.Tool{}

	for _, tool := range cat.Reader().List() {
		if tool.Server == server {
			got[tool.Name] = tool
		}
	}

	require.Contains(t, got, testserver.ToolSearch)
	assert.Equal(t, testserver.ToolSearch, got[testserver.ToolSearch].Name)
	assert.NotEmpty(t, got[testserver.ToolSearch].InputSchema)
	assert.Contains(t, string(got[testserver.ToolSearch].InputSchema), "name")
	assert.Equal(t, tools.AccessPure, got[testserver.ToolSearch].Access)
	assert.Equal(t, tools.AccessImpure, got[testserver.ToolAdd].Access)
	assert.NotContains(t, got, testserver.ToolWhisper)

	res, err := cat.Reader().Call(context.Background(), tools.Call{
		Server:    server,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"from the pond"}`),
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "from the pond")
}

func allowConfig(in map[string]testserver.Allow) map[string]config.ToolAllow {
	out := make(map[string]config.ToolAllow, len(in))
	for name, allow := range in {
		out[name] = config.ToolAllow{Access: allow.Access, Approval: allow.Approval}
	}

	return out
}

func ownAllow(in map[string]testserver.Allow) map[string]tools.Allow {
	out := make(map[string]tools.Allow, len(in))
	for name, allow := range in {
		out[name] = tools.Allow{Access: allow.Access, Approval: allow.Approval}
	}

	return out
}

func serverNamed(t *testing.T, cat *tools.Catalogue, name string) tools.ServerStatus {
	t.Helper()

	for _, st := range cat.Status() {
		if st.Name == name {
			return st
		}
	}

	t.Fatalf("server %s not in status", name)

	return tools.ServerStatus{}
}
