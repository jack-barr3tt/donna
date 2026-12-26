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
