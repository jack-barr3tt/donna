package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestInferenceUsageAPI(t *testing.T) {
	pool := testdb.Open(t)
	devices, key := testAccount(t, pool)
	st := store.New(pool)

	require.NoError(t, st.InsertInferenceCall(context.Background(), store.InferenceCallInsert{
		Kind: "chat", Purpose: "agent_turn", Model: "chat-a",
		PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25, OK: true,
	}))
	require.NoError(t, st.InsertInferenceCall(context.Background(), store.InferenceCallInsert{
		Kind: "embedding", Purpose: "memory_query_embed", Model: "embed-a",
		PromptTokens: 4, TotalTokens: 4, OK: true,
	}))

	app := api.NewApp()
	app.Use(auth.Middleware(devices, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, devices, nil, nil)
	srv.SetUsage(st)
	api.RegisterHandlers(app, srv)

	unauth := request(t, app, http.MethodGet, "/api/inference/usage", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/api/inference/usage", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var usage apitypes.InferenceUsage
	require.NoError(t, json.Unmarshal([]byte(got.Body), &usage))
	assert.Equal(t, apitypes.Day, usage.Bucket)
	assert.Equal(t, 2, usage.Totals.Calls)
	assert.Equal(t, 29, usage.Totals.TotalTokens)
	require.Len(t, usage.ByPurpose, 2)
	require.NotEmpty(t, usage.Series)
	require.Len(t, usage.Recent, 2)
	assert.Equal(t, 2, usage.RecentTotal)
	assert.Nil(t, usage.RecentCursor)

	bad := request(t, app, http.MethodGet, "/api/inference/usage?from="+time.Now().UTC().Format(time.RFC3339)+"&to="+time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode)
}
