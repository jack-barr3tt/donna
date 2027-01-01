package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/registry"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestGetRegistryHome(t *testing.T) {
	upstream := fakeMCPTC(t)
	app, key := startRegistryAPI(t, upstream.URL)

	unauth := request(t, app, http.MethodGet, "/api/tools/registry", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/api/tools/registry", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var home apitypes.RegistryHome
	require.NoError(t, json.Unmarshal([]byte(got.Body), &home))
	require.Len(t, home.Categories, 1)
	assert.Equal(t, "productivity", home.Categories[0].Slug)
	require.Len(t, home.Categories[0].Servers, 2)
	assert.Equal(t, "pond", home.Categories[0].Servers[0].Name)
	assert.Equal(t, "excel", home.Categories[0].Servers[1].Name)
	require.NotNil(t, home.Categories[0].Servers[0].IconUrl)
	assert.Equal(t, upstream.URL+"/media/icons/pond.webp", *home.Categories[0].Servers[0].IconUrl)
	assert.True(t, home.Categories[0].Servers[0].Installable)
}

func TestSearchRegistryServers(t *testing.T) {
	upstream := fakeMCPTC(t)
	app, key := startRegistryAPI(t, upstream.URL)

	got := request(t, app, http.MethodGet, "/api/tools/registry/search?q=pond", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var listed apitypes.RegistryServerList
	require.NoError(t, json.Unmarshal([]byte(got.Body), &listed))
	require.Len(t, listed.Servers, 1)
	assert.Equal(t, 1, listed.Total)
	assert.Equal(t, "pond", listed.Servers[0].Name)
}

func TestSearchRegistryServersRejectsEmptyQuery(t *testing.T) {
	app, key := startRegistryAPI(t, "http://127.0.0.1:1")

	got := request(t, app, http.MethodGet, "/api/tools/registry/search?q=", "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, got.StatusCode, got.Body)
}

func TestGetRegistryCategory(t *testing.T) {
	upstream := fakeMCPTC(t)
	app, key := startRegistryAPI(t, upstream.URL)

	got := request(t, app, http.MethodGet, "/api/tools/registry/categories/productivity", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var category apitypes.RegistryCategory
	require.NoError(t, json.Unmarshal([]byte(got.Body), &category))
	assert.Equal(t, "Productivity", category.Name)
	require.Len(t, category.Servers, 2)
	assert.Equal(t, 2, category.Total)
	assert.True(t, category.Servers[0].Installable)
}

func TestGetRegistryServer(t *testing.T) {
	upstream := fakeMCPTC(t)
	app, key := startRegistryAPI(t, upstream.URL)

	got := request(t, app, http.MethodGet, "/api/tools/registry/listings/excel", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var server apitypes.RegistryServer
	require.NoError(t, json.Unmarshal([]byte(got.Body), &server))
	assert.True(t, server.Installable)
	require.NotNil(t, server.Local)
	assert.Equal(t, "uvx", server.Local.Command)
}

func fakeMCPTC(t *testing.T) *httptest.Server {
	t.Helper()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/index.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"s":"pond","n":"Pond","t":"A duck pond.","c":"productivity","k":"remote","a":"none","i":"/media/icons/pond.webp"},
				{"s":"excel","n":"Excel","t":"Workbooks.","c":"productivity","k":"local","a":"none","i":"/media/icons/excel.webp"}
			]`))
		case "/directory.md":
			w.Header().Set("Content-Type", "text/markdown")

			if r.URL.Query().Get("q") == "pond" {
				_, _ = w.Write([]byte("## Results\n\n- [Pond](http://example/i/pond) · A duck pond. · No sign-in\n"))
				return
			}

			_, _ = w.Write([]byte("## Category\n\n- [Productivity 2](http://example/c/productivity)\n"))
		case "/c/productivity.md":
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte("## Results\n\n- [Pond](http://example/i/pond) · A duck pond. · No sign-in\n- [Excel](http://example/i/excel) · Workbooks. · Local\n"))
		case "/i/excel.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"slug":"excel","name":"Excel","kind":"local","transport":"stdio","install_command":"uvx excel-mcp-server"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)

	return upstream
}

func startRegistryAPI(t *testing.T, registryURL string) (*fiber.App, string) {
	t.Helper()

	pool := testdb.Open(t)
	devices, key := testAccount(t, pool)

	app := api.NewApp()
	app.Use(auth.Middleware(devices, api.RequiresAuth, api.OperationID))
	apiServer := api.NewServer(nil, devices, nil, nil)
	apiServer.SetRegistry(registry.New(registryURL))
	api.RegisterHandlers(app, apiServer)

	return app, key
}
