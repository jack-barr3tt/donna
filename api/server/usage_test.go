package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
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
	assert.Equal(t, apitypes.InferenceUsageBucketDay, usage.Bucket)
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

func TestToolUsageAPI(t *testing.T) {
	pool := testdb.Open(t)
	devices, key := testAccount(t, pool)
	st := store.New(pool)
	ctx := context.Background()

	threadID := insertUsageThread(t, pool)
	planID := insertUsagePlan(t, pool, threadID)
	now := time.Now().UTC()

	require.NoError(t, st.InsertToolServer(ctx, store.ToolServer{
		Name: "pond", URL: "http://127.0.0.1:9/mcp", Auth: "none", Trust: "trusted",
	}))
	require.NoError(t, st.InsertToolServerTool(ctx, "pond", store.ToolServerTool{
		Name: "ducks_search", Access: "pure", Approval: "auto", Enabled: true,
	}))
	require.NoError(t, st.InsertToolServerTool(ctx, "pond", store.ToolServerTool{
		Name: "ducks_feed", Access: "impure", Approval: "manual", Enabled: true,
	}))
	require.NoError(t, st.InsertToolCall(ctx, store.ToolCall{
		ID: uuid.New(), PlanID: planID, ThreadID: threadID, Position: 0,
		Server: "pond", Tool: "ducks_search", Arguments: []byte(`{}`), Summary: "Search ducks",
		Status: "done", ExecutedAt: &now,
	}))
	require.NoError(t, st.InsertToolCall(ctx, store.ToolCall{
		ID: uuid.New(), PlanID: planID, ThreadID: threadID, Position: 1,
		Server: "pond", Tool: "ducks_count", Arguments: []byte(`{}`), Summary: "Count ducks",
		Status: "proposed",
	}))

	app := api.NewApp()
	app.Use(auth.Middleware(devices, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, devices, nil, nil)
	srv.SetUsage(st)
	api.RegisterHandlers(app, srv)

	unauth := request(t, app, http.MethodGet, "/api/tools/usage", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/api/tools/usage", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var usage apitypes.ToolUsage
	require.NoError(t, json.Unmarshal([]byte(got.Body), &usage))
	assert.Equal(t, apitypes.ToolUsageBucketDay, usage.Bucket)
	assert.Equal(t, 1, usage.Totals.Calls)
	assert.Equal(t, 0, usage.Totals.Failed)
	assert.Equal(t, "pond", usage.ByServer[0].Name)
	assert.Equal(t, 1, usage.ByServer[0].Calls)
	jsServer := toolUsageGroup(t, usage.ByServer, "js")
	assert.Equal(t, 0, jsServer.Calls)
	assert.Equal(t, "ducks_search", usage.ByTool[0].Tool)
	assert.Equal(t, 1, usage.ByTool[0].Calls)
	feed := toolUsageTool(t, usage.ByTool, "pond", "ducks_feed")
	assert.Equal(t, 0, feed.Calls)
	run := toolUsageTool(t, usage.ByTool, "js", "run")
	assert.Equal(t, 0, run.Calls)
	require.NotEmpty(t, usage.Series)
	assert.Equal(t, "pond", usage.Series[0].Server)
	assert.Equal(t, "ducks_search", usage.Series[0].Tool)

	for _, point := range usage.Series {
		assert.Equal(t, "ducks_search", point.Tool)
	}

	bad := request(t, app, http.MethodGet, "/api/tools/usage?from="+time.Now().UTC().Format(time.RFC3339)+"&to="+time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode)
}

func toolUsageGroup(t *testing.T, groups []apitypes.ToolUsageGroup, name string) apitypes.ToolUsageGroup {
	t.Helper()

	for _, group := range groups {
		if group.Name == name {
			return group
		}
	}

	require.FailNow(t, "missing server", name)

	return apitypes.ToolUsageGroup{}
}

func toolUsageTool(t *testing.T, tools []apitypes.ToolUsageTool, server, tool string) apitypes.ToolUsageTool {
	t.Helper()

	for _, item := range tools {
		if item.Server == server && item.Tool == tool {
			return item
		}
	}

	require.FailNow(t, "missing tool", server+"."+tool)

	return apitypes.ToolUsageTool{}
}

func insertUsageThread(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO threads (id, source, captured_at, captured_tz, trust, status)
		VALUES ($1, 'text', now(), 'Europe/London', 'trusted', 'received')
	`, id)
	require.NoError(t, err)

	return id
}

func insertUsagePlan(t *testing.T, pool *pgxpool.Pool, threadID uuid.UUID) uuid.UUID {
	t.Helper()

	messageID := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO messages (id, thread_id, role, body, trigger, outcome)
		VALUES ($1, $2, 'agent', 'Look up ducks', 'thread', 'plan')
	`, messageID, threadID)
	require.NoError(t, err)

	planID := uuid.New()
	_, err = pool.Exec(context.Background(), `
		INSERT INTO plans (id, message_id, thread_id, summary, status)
		VALUES ($1, $2, $3, 'Look up ducks', 'finished')
	`, planID, messageID, threadID)
	require.NoError(t, err)

	return planID
}
