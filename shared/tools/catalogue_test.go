package tools_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestAllowListOverHTTP(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)
	cat := startExternal(t, ctx, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: testserver.AllowList(),
	})
	assertListed(t, cat, testserver.ServerName)
}

func TestAllowListOverSSE(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.SSEHandler())
	t.Cleanup(httpSrv.Close)
	cat := startExternal(t, ctx, extServer{
		URL:       httpSrv.URL,
		Transport: tools.TransportSSE,
		Trust:     "trusted",
		Note:      testserver.ServerNote,
		Tools:     testserver.AllowList(),
	})
	assertListed(t, cat, testserver.ServerName)
}

func TestProbeSSE(t *testing.T) {
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.SSEHandler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{CallTimeout: 5 * time.Second})
	got, err := cat.Probe(t.Context(), tools.ProbeInput{URL: httpSrv.URL, Transport: tools.TransportSSE})
	require.NoError(t, err)
	assert.Equal(t, tools.TransportSSE, got.Transport)
	assert.Equal(t, "none", got.Auth)
	require.NotEmpty(t, got.Tools)
}

func TestProbeFallsBackToSSE(t *testing.T) {
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.SSEHandler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{CallTimeout: 5 * time.Second})
	got, err := cat.Probe(t.Context(), tools.ProbeInput{URL: httpSrv.URL})
	require.NoError(t, err)
	assert.Equal(t, tools.TransportSSE, got.Transport)
	require.NotEmpty(t, got.Tools)
}

func TestListSortsServersAndTools(t *testing.T) {
	ctx := context.Background()

	alpha := testserver.New()
	alphaHTTP := httptest.NewServer(alpha.Handler())
	t.Cleanup(alphaHTTP.Close)

	pond := testserver.New()
	pondHTTP := httptest.NewServer(pond.Handler())
	t.Cleanup(pondHTTP.Close)

	cat, store := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour, ResultMaxTokens: 2000})
	_, err := store.Create(ctx, saveExt("pond", extServer{
		URL:   pondHTTP.URL,
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}))
	require.NoError(t, err)
	_, err = store.Create(ctx, saveExt("alpha", extServer{
		URL:   alphaHTTP.URL,
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}))
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	require.True(t, serverNamed(t, cat, "alpha").Healthy, serverNamed(t, cat, "alpha").Error)
	require.True(t, serverNamed(t, cat, "pond").Healthy, serverNamed(t, cat, "pond").Error)

	first := cat.Reader().List()
	require.NotEmpty(t, first)
	assert.True(t, sort.SliceIsSorted(first, func(i, j int) bool {
		if first[i].Server != first[j].Server {
			return first[i].Server < first[j].Server
		}

		return first[i].Name < first[j].Name
	}))

	var servers []string

	seen := map[string]bool{}

	for _, tool := range first {
		if seen[tool.Server] {
			continue
		}

		seen[tool.Server] = true
		servers = append(servers, tool.Server)
	}

	assert.Equal(t, []string{"alpha", "pond"}, servers)

	for range 20 {
		assert.Equal(t, first, cat.Reader().List())
	}
}

func TestReaderRefusesImpureAndMissingAccess(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := testserver.AllowList()
	allow[testserver.ToolSearch] = testserver.Allow{}
	cat := startExternal(t, ctx, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: allow,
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

	res, err := cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolSearch,
		Arguments: json.RawMessage(`{"name":"hello"}`),
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "hello")
}

func TestTimeoutUnknownAndRefusedNeverSent(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := testserver.AllowList()
	allow[testserver.ToolWait] = testserver.Allow{Access: "impure", Approval: "manual"}
	cat := startExternalOpts(t, ctx, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: allow,
	}, tools.Options{
		CallTimeout:     200 * time.Millisecond,
		ReconnectEvery:  time.Hour,
		ResultMaxTokens: 2000,
	})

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

	down, store := newStoredCatalogue(t, tools.Options{
		CallTimeout:    200 * time.Millisecond,
		ReconnectEvery: time.Hour,
	})
	_, err = store.Create(ctx, saveExt(testserver.ServerName, extServer{
		URL: refusedURL,
		Tools: map[string]testserver.Allow{
			testserver.ToolAdd: {Access: "impure"},
		},
	}))
	require.NoError(t, err)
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
	ownHTTP := httptest.NewServer(own.Handler())
	t.Cleanup(ownHTTP.Close)

	ext := testserver.New()
	httpSrv := httptest.NewServer(ext.Handler())
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour})
	_, err := store.Create(ctx, saveExt("ext", extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}))
	require.NoError(t, err)
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  "own",
		URL:   ownHTTP.URL,
		Trust: "trusted",
		Tools: ownAllow(testserver.AllowList()),
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	callCtx := tools.CallContext{
		ThreadID: "cap-1",
		CallID:   "call-1",
		Approved: true,
		Trust:    tools.TrustTrusted,
		URLs:     []string{"https://example.com/a"},
	}
	_, err = cat.Reader().Call(ctx, tools.Call{
		Server:    "own",
		Tool:      testserver.ToolMeta,
		Arguments: json.RawMessage(`{}`),
		Context:   callCtx,
	})
	require.NoError(t, err)

	got := own.LastMeta()
	require.NotNil(t, got)
	assert.Equal(t, "cap-1", got["donna/thread_id"])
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
	assert.NotContains(t, extMeta, "donna/thread_id")
	assert.NotContains(t, extMeta, "donna/call_id")
}

func TestHealthRecoverySameAddress(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	ln := httptest.NewServer(srv.Handler())
	url := ln.URL

	cat := startExternalOpts(t, ctx, extServer{
		URL:   url,
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}, tools.Options{
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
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
	require.NoError(t, cat.Ready())
}

func TestReadyRequiresEveryServer(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)
	cat := startExternalOpts(t, ctx, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}, tools.Options{
		ReconnectEvery: 50 * time.Millisecond,
		PingTimeout:    100 * time.Millisecond,
	})
	require.NoError(t, cat.Ready())

	httpSrv.Close()
	require.Eventually(t, func() bool {
		return cat.Ready() != nil
	}, 3*time.Second, 20*time.Millisecond)
	assert.ErrorIs(t, cat.Ready(), tools.ErrUnavailable)
}

func TestMissingListedToolMarksUnhealthy(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := testserver.AllowList()
	allow["does_not_exist"] = testserver.Allow{Access: "pure"}
	cat, _ := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour})
	_, err := cat.Create(ctx, saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Tools: allow,
	}))
	require.NoError(t, err)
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

	cat := startExternal(t, ctx, extServer{
		URL:   httpSrv.URL,
		Auth:  "bearer",
		Token: "duck-pond-token",
		Trust: "trusted",
		Tools: testserver.AllowList(),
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
	ownHTTP := httptest.NewServer(own.Handler())
	t.Cleanup(ownHTTP.Close)

	ownCat := tools.New(tools.Options{ReconnectEvery: time.Hour})
	require.NoError(t, ownCat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   ownHTTP.URL,
		Trust: "trusted",
		Tools: ownAllow(testserver.AllowList()),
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

func TestUpdateAuthFromOAuthToBearer(t *testing.T) {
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

	cat, _ := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour, ResultMaxTokens: 2000})
	_, err := cat.Create(ctx, saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Auth:  "oauth",
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}))
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	assert.Empty(t, cat.Reader().List())

	_, err = cat.Update(ctx, testserver.ServerName, saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Auth:  "bearer",
		Token: "duck-pond-token",
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}))
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return len(cat.Reader().List()) > 0
	}, 3*time.Second, 20*time.Millisecond)
	assertListed(t, cat, testserver.ServerName)
}

func TestSaveReloadAndDeleteWithoutRestart(t *testing.T) {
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

	cat, _ := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour, ResultMaxTokens: 2000})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	assert.Empty(t, cat.Reader().List())

	_, err := cat.Create(ctx, saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Auth:  "bearer",
		Token: "duck-pond-token",
		Trust: "trusted",
		Tools: testserver.AllowList(),
	}))
	require.NoError(t, err)

	listed := map[string]tools.Tool{}
	for _, tool := range cat.Reader().List() {
		listed[tool.Name] = tool
	}

	require.Contains(t, listed, testserver.ToolSearch)
	assert.NotContains(t, listed, testserver.ToolWhisper)

	require.NoError(t, cat.Remove(ctx, testserver.ServerName))
	assert.Empty(t, cat.Reader().List())
}

func TestListPicksUpStoreChangesFromAnotherProcess(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	cat, store := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour, ResultMaxTokens: 2000})
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	assert.Empty(t, cat.Reader().List())

	allow := testserver.AllowList()
	_, err := store.Create(ctx, saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: allow,
	}))
	require.NoError(t, err)

	listed := map[string]tools.Tool{}
	for _, tool := range cat.Reader().List() {
		listed[tool.Name] = tool
	}

	require.Contains(t, listed, testserver.ToolSearch)

	disabled := saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: allow,
	})
	for i, tool := range disabled.Tools {
		if tool.Name == testserver.ToolSearch {
			disabled.Tools[i].Enabled = false
		}
	}

	_, err = store.Update(ctx, testserver.ServerName, disabled)
	require.NoError(t, err)

	listed = map[string]tools.Tool{}
	for _, tool := range cat.Reader().List() {
		listed[tool.Name] = tool
	}

	assert.NotContains(t, listed, testserver.ToolSearch)

	require.NoError(t, store.Delete(ctx, testserver.ServerName))
	assert.Empty(t, cat.Reader().List())
}

func TestNewlyPublishedToolStaysDisabled(t *testing.T) {
	ctx := context.Background()
	srv := testserver.New()
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	allow := testserver.AllowList()
	delete(allow, testserver.ToolWhisper)

	cat, store := newStoredCatalogue(t, tools.Options{ReconnectEvery: time.Hour})
	_, err := store.Create(ctx, saveExt(testserver.ServerName, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: allow,
	}))
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	listed := map[string]tools.Tool{}
	for _, tool := range cat.Reader().List() {
		listed[tool.Name] = tool
	}

	assert.NotContains(t, listed, testserver.ToolWhisper)

	st := serverNamed(t, cat, testserver.ServerName)

	var whisper tools.ToolStatus

	for _, tool := range st.Tools {
		if tool.Name == testserver.ToolWhisper {
			whisper = tool
		}
	}

	assert.Equal(t, testserver.ToolWhisper, whisper.Name)
	assert.False(t, whisper.Enabled)

	rec, ok, err := store.Get(ctx, testserver.ServerName)
	require.NoError(t, err)
	require.True(t, ok)

	found := false

	for _, tool := range rec.Tools {
		if tool.Name == testserver.ToolWhisper {
			found = true

			assert.False(t, tool.Enabled)
		}
	}

	assert.True(t, found)
}

func TestConcurrentImpureCallsStayHealthy(t *testing.T) {
	ctx := context.Background()
	pond := testserver.New()
	httpSrv := httptest.NewServer(pond.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 20 * time.Millisecond})
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: ownAllow(testserver.AllowList()),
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
	cat := startExternal(t, ctx, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: testserver.AllowList(),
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

	allow := testserver.AllowList()
	allow[testserver.ToolCount] = testserver.Allow{Access: "impure"}
	cat := startExternal(t, ctx, extServer{
		URL:   httpSrv.URL,
		Trust: "trusted",
		Tools: allow,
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

type extServer struct {
	URL       string
	Auth      string
	Token     string
	Trust     string
	Note      string
	Transport string
	Tools     map[string]testserver.Allow
}

func startExternal(t *testing.T, ctx context.Context, server extServer) *tools.Catalogue {
	t.Helper()

	return startExternalOpts(t, ctx, server, tools.Options{
		ResultMaxTokens: 2000,
		ReconnectEvery:  time.Hour,
	})
}

func startExternalOpts(t *testing.T, ctx context.Context, server extServer, opt tools.Options) *tools.Catalogue {
	t.Helper()

	cat, store := newStoredCatalogue(t, opt)
	_, err := store.Create(ctx, saveExt(testserver.ServerName, server))
	require.NoError(t, err)
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	require.NotEmpty(t, cat.Reader().List(), serverNamed(t, cat, testserver.ServerName).Error)

	return cat
}

func newStoredCatalogue(t *testing.T, opt tools.Options) (*tools.Catalogue, *tools.Store) {
	t.Helper()

	pool := testdb.Open(t)
	creds, err := tools.NewCredentials(pool, hex.EncodeToString(bytes.Repeat([]byte{0x33}, crypto.KeySize)))
	require.NoError(t, err)

	store := tools.NewStore(pool, creds)
	opt.Store = store

	return tools.New(opt), store
}

func saveExt(name string, server extServer) tools.SaveServer {
	auth := server.Auth
	if auth == "" {
		auth = "none"
	}

	toolsList := make([]tools.ToolRecord, 0, len(server.Tools))
	for tool, allow := range server.Tools {
		toolsList = append(toolsList, tools.ToolRecord{
			Name:     tool,
			Access:   allow.Access,
			Approval: allow.Approval,
			Enabled:  true,
		})
	}

	return tools.SaveServer{
		Name:      name,
		URL:       server.URL,
		Auth:      auth,
		Token:     server.Token,
		Trust:     server.Trust,
		Note:      server.Note,
		Transport: server.Transport,
		Tools:     toolsList,
	}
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
