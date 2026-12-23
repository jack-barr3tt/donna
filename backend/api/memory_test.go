package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/memory"
)

func TestMemoryAPIMatchesSearch(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)
	mem := memory.New(pool, memory.Options{TopK: 15, PinnedTokenBudget: 1500})
	ctx := context.Background()

	created, err := mem.Create(ctx, memory.CreateInput{
		Subject: "Priya", Content: "Friend from university.",
	})
	require.NoError(t, err)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.APIPath, api.RobotAPIPath))
	srv := api.NewServer(nil, store, nil, nil)
	srv.SetAuth(store)
	srv.SetMemory(mem)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/memories", "", nil).StatusCode)

	found, err := mem.Search(ctx, memory.Query{Text: "Priya"})
	require.NoError(t, err)
	require.Len(t, found, 1)

	got := request(t, app, http.MethodGet, "/memories?query=Priya", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var list api.MemoryList
	require.NoError(t, json.Unmarshal([]byte(got.Body), &list))
	require.Len(t, list.Memories, 1)
	assert.Equal(t, created.ID.String(), list.Memories[0].Id.String())
	assert.Equal(t, found[0].Subject, list.Memories[0].Subject)
	assert.True(t, list.Memories[0].Unconfirmed)
	assert.Equal(t, 1500, list.PinnedTokenBudget)
}
