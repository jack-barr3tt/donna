package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestMemoryAPIListsAndGets(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)
	mem := memory.New(pool, memory.Options{TopK: 15})

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, store, nil, nil)
	srv.SetAuth(store)
	srv.SetMemory(mem)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/memories", "", nil).StatusCode)

	created, err := mem.Create(context.Background(), memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	got := request(t, app, http.MethodGet, "/api/memories?query=Priya", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var list apitypes.MemoryList
	require.NoError(t, json.Unmarshal([]byte(got.Body), &list))
	require.Len(t, list.Memories, 1)
	assert.Equal(t, 1, list.Total)
	assert.Nil(t, list.Cursor)
	assert.Equal(t, created.ID.String(), list.Memories[0].Id.String())
	assert.Equal(t, created.Content, list.Memories[0].Content)

	item := request(t, app, http.MethodGet, "/api/memories/"+created.ID.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, item.StatusCode, item.Body)
}

func TestMemoryAPICreatesAndHidesCloseMatch(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)
	mem := memory.New(pool, memory.Options{TopK: 15})

	workers := jobs.NewWorkers()
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	mem.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, store, nil, nil)
	srv.SetAuth(store)
	srv.SetMemory(mem)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/api/memories", "", map[string]any{
		"content": "Priya is a friend from university.",
	}).StatusCode)

	empty := request(t, app, http.MethodPost, "/api/memories", "Bearer "+key, map[string]any{
		"content": "  ",
	})
	assert.Equal(t, http.StatusBadRequest, empty.StatusCode, empty.Body)

	created := request(t, app, http.MethodPost, "/api/memories", "Bearer "+key, map[string]any{
		"content": "Priya is a friend from university.",
		"tags":    []string{"people"},
	})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)

	var item apitypes.Memory
	require.NoError(t, json.Unmarshal([]byte(created.Body), &item))
	assert.Equal(t, "Priya is a friend from university.", item.Content)
	assert.Equal(t, []string{"people"}, item.Tags)

	dup := request(t, app, http.MethodPost, "/api/memories", "Bearer "+key, map[string]any{
		"content": "Priya is a friend from university.",
	})
	require.Equal(t, http.StatusConflict, dup.StatusCode, dup.Body)

	var matches apitypes.MemoryCloseMatches
	require.NoError(t, json.Unmarshal([]byte(dup.Body), &matches))
	require.NotEmpty(t, matches.Candidates)
	assert.Equal(t, item.Id.String(), matches.Candidates[0].Id.String())
}
