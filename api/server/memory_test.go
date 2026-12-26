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

func TestMemoryAPIMatchesSearch(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)
	mem := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	created, err := mem.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, store, nil, nil)
	srv.SetAuth(store)
	srv.SetMemory(mem)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/memories", "", nil).StatusCode)

	found, err := mem.Search(ctx, memory.Query{Text: "Priya"})
	require.NoError(t, err)
	require.Len(t, found, 1)

	got := request(t, app, http.MethodGet, "/api/memories?query=Priya", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var list apitypes.MemoryList
	require.NoError(t, json.Unmarshal([]byte(got.Body), &list))
	require.Len(t, list.Memories, 1)
	assert.Equal(t, created.ID.String(), list.Memories[0].Id.String())
	assert.Equal(t, found[0].Content, list.Memories[0].Content)

	gotMemory, err := mem.Get(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, gotMemory.UseCount)
	assert.Nil(t, gotMemory.LastUsedAt)
	assert.True(t, gotMemory.UpdatedAt.Equal(created.UpdatedAt))
}

func TestMemoryAPIReturnsLinkDirection(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)
	mem := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	priya, err := mem.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	york, err := mem.Create(ctx, memory.CreateInput{
		Content: "Priya lives in York.",
	})
	require.NoError(t, err)

	link, err := mem.Link(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, store, nil, nil)
	srv.SetAuth(store)
	srv.SetMemory(mem)
	api.RegisterHandlers(app, srv)

	got := request(t, app, http.MethodGet, "/api/memories/"+priya.ID.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var item apitypes.Memory
	require.NoError(t, json.Unmarshal([]byte(got.Body), &item))
	require.Len(t, item.Linked, 1)
	assert.Equal(t, york.ID.String(), item.Linked[0].Id.String())
	assert.Equal(t, link.ID.String(), item.Linked[0].LinkId.String())
	assert.Equal(t, priya.ID.String(), item.Linked[0].FromId.String())
	assert.Equal(t, york.ID.String(), item.Linked[0].ToId.String())
	assert.Equal(t, "lives_in", item.Linked[0].Relation)

	got = request(t, app, http.MethodGet, "/api/memories/"+york.ID.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)
	require.NoError(t, json.Unmarshal([]byte(got.Body), &item))
	require.Len(t, item.Linked, 1)
	assert.Equal(t, priya.ID.String(), item.Linked[0].Id.String())
	assert.Equal(t, link.ID.String(), item.Linked[0].LinkId.String())
	assert.Equal(t, priya.ID.String(), item.Linked[0].FromId.String())
	assert.Equal(t, york.ID.String(), item.Linked[0].ToId.String())
}

func TestMemoryAPICreatesAndEmbeds(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)
	mem := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	workers := jobs.NewWorkers()
	client, err := jobs.New(pool, workers)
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

	got := request(t, app, http.MethodGet, "/api/memories/"+item.Id.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var jobsQueued int
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT count(*) FROM river.river_job
		WHERE kind = 'memory_embed' AND args->>'memory_id' = $1
	`, item.Id.String()).Scan(&jobsQueued))
	assert.Equal(t, 1, jobsQueued)

	dup := request(t, app, http.MethodPost, "/api/memories", "Bearer "+key, map[string]any{
		"content": "Priya is a friend from university.",
	})
	require.Equal(t, http.StatusConflict, dup.StatusCode, dup.Body)

	var matches apitypes.MemoryCloseMatches
	require.NoError(t, json.Unmarshal([]byte(dup.Body), &matches))
	require.NotEmpty(t, matches.Candidates)
	assert.Equal(t, item.Id.String(), matches.Candidates[0].Id.String())

	listed, err := mem.List(ctx, memory.Query{})
	require.NoError(t, err)
	assert.Len(t, listed, 1)

	forced := request(t, app, http.MethodPost, "/api/memories", "Bearer "+key, map[string]any{
		"content": "Priya is a friend from university.",
		"force":   true,
	})
	require.Equal(t, http.StatusCreated, forced.StatusCode, forced.Body)

	listed, err = mem.List(ctx, memory.Query{})
	require.NoError(t, err)
	assert.Len(t, listed, 2)
}
