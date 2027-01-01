package registry_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/registry"
)

func TestHomeCategorySearchAndListing(t *testing.T) {
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		assert.Equal(t, "Donna (+https://github.com/jack-barr3tt/donna)", r.Header.Get("User-Agent"))
		w.Header().Set("ETag", `"catalogue"`)

		switch r.URL.Path {
		case "/api/index.json":
			w.Header().Set("Cache-Control", "public, max-age=300")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"s":"pond","n":"Pond","t":"A duck pond.","c":"productivity","k":"remote","a":"none","i":"/media/icons/pond.webp"},
				{"s":"linear","n":"Linear","t":"Issues.","c":"productivity","k":"remote","a":"oauth","i":"/media/icons/linear.webp"},
				{"s":"excel","n":"Excel","t":"Workbooks.","c":"productivity","k":"local","a":"none","i":"/media/icons/excel.webp"},
				{"s":"dropbox","n":"Dropbox","t":"Files.","c":"productivity","k":"remote","a":"oauth","i":"/media/icons/dropbox.webp"},
				{"s":"notion","n":"Notion","t":"Pages.","c":"productivity","k":"remote","a":"oauth","i":"/media/icons/notion.webp"},
				{"s":"todoist","n":"Todoist","t":"Tasks.","c":"productivity","k":"remote","a":"oauth","i":"/media/icons/todoist.webp"},
				{"s":"asana","n":"Asana","t":"Projects.","c":"productivity","k":"remote","a":"oauth","i":"/media/icons/asana.webp"},
				{"s":"memory","n":"Memory","t":"A local graph.","c":"utilities","k":"local","a":"none","i":"/media/icons/memory.webp"}
			]`))
		case "/directory.md":
			w.Header().Set("Cache-Control", "public, max-age=60")
			w.Header().Set("Content-Type", "text/markdown")

			if r.URL.Query().Get("q") == "pond" {
				if r.URL.Query().Get("page") == "2" {
					_, _ = w.Write([]byte("## Results\n\n- [Memory](http://example/i/memory) · A local graph. · Local\n"))

					return
				}

				_, _ = w.Write([]byte("## Results\n\n- [Pond](http://example/i/pond) · A duck pond. · No sign-in\n\n[Next](http://example/directory?q=pond&sort=popular&page=2)\n"))

				return
			}

			_, _ = w.Write([]byte("## Category\n\n- [All servers 8](http://example/directory)\n- [Productivity 7](http://example/c/productivity)\n- [Utilities 1](http://example/c/utilities)\n"))
		case "/c/productivity.md":
			assert.Equal(t, "popular", r.URL.Query().Get("sort"))
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte("## Category\n\n- [Productivity 7](http://example/c/productivity)\n\n## Results\n\n- [Notion, verified](http://example/i/notion) · Pages. · Sign-in\n- [Linear, verified](http://example/i/linear) · Issues. · Sign-in\n- [Excel](http://example/i/excel) · Workbooks. · Local\n- [Dropbox](http://example/i/dropbox) · Files. · Sign-in\n- [Todoist](http://example/i/todoist) · Tasks. · Sign-in\n- [Asana](http://example/i/asana) · Projects. · Sign-in\n- [Pond](http://example/i/pond) · A duck pond. · No sign-in\n"))
		case "/c/utilities.md":
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte("## Results\n\n- [Memory](http://example/i/memory) · A local graph. · Local\n"))
		case "/i/pond.json":
			w.Header().Set("Cache-Control", "public, max-age=600")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"slug":"pond","name":"Pond","tagline":"A duck pond.","category":"productivity","kind":"remote","transport":"streamable-http","auth":"none","endpoint":"https://pond.example/mcp","icon":"https://pond.example/icon.png","link":"https://mcp.tc/i/pond"}`))
		case "/i/excel.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"slug":"excel","name":"Excel","tagline":"Workbooks.","category":"productivity","kind":"local","transport":"stdio","auth":"none","install_command":"uvx excel-mcp-server stdio"}`))
		case "/i/memory.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"slug":"memory","name":"Memory","tagline":"A local graph.","category":"utilities","kind":"local","transport":"stdio","auth":"none","install_command":"npx -y @modelcontextprotocol/server-memory"}`))
		case "/i/missing.json":
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := registry.New(srv.URL)

	home, err := client.Home(t.Context())
	require.NoError(t, err)
	require.Len(t, home.Categories, 2)
	assert.Equal(t, "productivity", home.Categories[0].Slug)
	assert.Equal(t, "Productivity", home.Categories[0].Name)
	require.Len(t, home.Categories[0].Servers, 6)
	assert.Equal(t, "notion", home.Categories[0].Servers[0].Name)
	assert.Equal(t, srv.URL+"/i/notion", home.Categories[0].Servers[0].ListingURL)
	assert.Equal(t, srv.URL+"/media/icons/notion.webp", home.Categories[0].Servers[0].IconURL)
	assert.True(t, home.Categories[0].Servers[0].Installable)
	assert.Equal(t, "asana", home.Categories[0].Servers[5].Name)
	assert.Equal(t, "utilities", home.Categories[1].Slug)
	require.Len(t, home.Categories[1].Servers, 1)
	assert.Equal(t, "memory", home.Categories[1].Servers[0].Name)

	for _, server := range home.Categories[0].Servers {
		assert.True(t, server.Installable)
	}

	category, err := client.Category(t.Context(), "productivity")
	require.NoError(t, err)
	require.Len(t, category.Servers, 7)
	assert.Equal(t, "pond", category.Servers[6].Name)

	for _, server := range category.Servers {
		assert.True(t, server.Installable)
	}

	found, err := client.Search(t.Context(), "pond")
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, "pond", found[0].Name)
	assert.Equal(t, "memory", found[1].Name)

	listing, err := client.Listing(t.Context(), "pond")
	require.NoError(t, err)
	assert.True(t, listing.Installable)
	require.Len(t, listing.Remotes, 1)
	assert.Equal(t, "https://pond.example/mcp", listing.Remotes[0].URL)
	assert.Equal(t, "https://mcp.tc/i/pond", listing.ListingURL)

	local, err := client.Listing(t.Context(), "excel")
	require.NoError(t, err)
	assert.True(t, local.Installable)
	require.NotNil(t, local.Local)
	assert.Equal(t, "uvx", local.Local.Command)
	assert.Equal(t, []string{"excel-mcp-server", "stdio"}, local.Local.Args)

	before := hits.Load()
	_, err = client.Home(t.Context())
	require.NoError(t, err)
	assert.Equal(t, before, hits.Load())
}

func TestSearchRejectsEmptyQuery(t *testing.T) {
	_, err := registry.New("http://127.0.0.1").Search(t.Context(), "  ")
	require.Error(t, err)
	assert.ErrorIs(t, err, registry.ErrInvalid)
}

func TestListingNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	}))
	t.Cleanup(srv.Close)

	_, err := registry.New(srv.URL).Listing(t.Context(), "missing")
	require.Error(t, err)
	assert.ErrorIs(t, err, registry.ErrNotFound)
}

func TestCacheRevalidatesWithETag(t *testing.T) {
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		assert.Equal(t, "/i/pond.json", r.URL.Path)

		if r.Header.Get("If-None-Match") == `"pond"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}

		w.Header().Set("ETag", `"pond"`)
		w.Header().Set("Cache-Control", "public, max-age=0")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"slug":"pond","name":"Pond","kind":"remote","transport":"streamable-http","endpoint":"https://pond.example/mcp"}`))
	}))
	t.Cleanup(srv.Close)

	client := registry.New(srv.URL)
	first, err := client.Listing(t.Context(), "pond")
	require.NoError(t, err)
	assert.True(t, first.Installable)

	second, err := client.Listing(t.Context(), "pond")
	require.NoError(t, err)
	assert.Equal(t, first.Remotes[0].URL, second.Remotes[0].URL)
	assert.Equal(t, int32(2), hits.Load())
}

func TestClassifySSERemote(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"slug":"sse","name":"SSE","kind":"remote","transport":"sse","endpoint":"https://sse.example/sse"}`))
	}))
	t.Cleanup(srv.Close)

	got, err := registry.New(srv.URL).Listing(t.Context(), "sse")
	require.NoError(t, err)
	assert.True(t, got.Installable)
	require.Len(t, got.Remotes, 1)
	assert.Equal(t, "sse", got.Remotes[0].Type)
}

func TestClassifyUnsupportedLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"slug":"docker","name":"Docker","kind":"local","transport":"stdio","install_command":"docker mcp gateway run"}`))
	}))
	t.Cleanup(srv.Close)

	got, err := registry.New(srv.URL).Listing(t.Context(), "docker")
	require.NoError(t, err)
	assert.False(t, got.Installable)
	assert.Contains(t, got.Reason, "npx or uvx")
}
