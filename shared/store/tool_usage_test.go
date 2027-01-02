package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestToolUsageAggregatesExecutedCalls(t *testing.T) {
	pool := testdb.Open(t)
	st := store.New(pool)
	ctx := context.Background()
	planID, threadID := insertUsagePlan(t, pool)

	now := time.Now().UTC()
	require.NoError(t, st.InsertToolCall(ctx, store.ToolCall{
		ID: uuid.New(), PlanID: planID, ThreadID: threadID, Position: 0,
		Server: "pond", Tool: "ducks_search", Arguments: []byte(`{}`), Summary: "Search ducks",
		Status: "done", ExecutedAt: &now,
	}))
	failedAt := now.Add(time.Minute)
	errText := "timeout"
	require.NoError(t, st.InsertToolCall(ctx, store.ToolCall{
		ID: uuid.New(), PlanID: planID, ThreadID: threadID, Position: 1,
		Server: "pond", Tool: "ducks_count", Arguments: []byte(`{}`), Summary: "Count ducks",
		Status: "failed", Error: &errText, ExecutedAt: &failedAt,
	}))
	require.NoError(t, st.InsertToolCall(ctx, store.ToolCall{
		ID: uuid.New(), PlanID: planID, ThreadID: threadID, Position: 2,
		Server: "memory", Tool: "search", Arguments: []byte(`{}`), Summary: "Search memory",
		Status: "proposed",
	}))

	old := now.Add(-48 * time.Hour)
	require.NoError(t, st.InsertToolCall(ctx, store.ToolCall{
		ID: uuid.New(), PlanID: planID, ThreadID: threadID, Position: 3,
		Server: "pond", Tool: "ducks_search", Arguments: []byte(`{}`), Summary: "Old search",
		Status: "done", ExecutedAt: &old,
	}))

	from := now.Add(-time.Hour)
	to := now.Add(time.Hour)

	totals, err := st.ToolUsageTotals(ctx, from, to)
	require.NoError(t, err)
	assert.Equal(t, 2, totals.Calls)
	assert.Equal(t, 1, totals.Failed)

	byServer, err := st.ToolUsageByServer(ctx, from, to)
	require.NoError(t, err)
	require.Len(t, byServer, 1)
	assert.Equal(t, "pond", byServer[0].Name)
	assert.Equal(t, 2, byServer[0].Calls)
	assert.Equal(t, 1, byServer[0].Failed)

	byTool, err := st.ToolUsageByTool(ctx, from, to)
	require.NoError(t, err)
	require.Len(t, byTool, 2)
	assert.Equal(t, "ducks_count", byTool[0].Tool)
	assert.Equal(t, 1, byTool[0].Failed)
	assert.Equal(t, "ducks_search", byTool[1].Tool)
	assert.Equal(t, 0, byTool[1].Failed)

	series, err := st.ToolUsageSeries(ctx, from, to, "hour")
	require.NoError(t, err)
	require.Len(t, series, 2)
	assert.Equal(t, "pond", series[0].Server)
	tools := []string{series[0].Tool, series[1].Tool}
	assert.ElementsMatch(t, []string{"ducks_count", "ducks_search"}, tools)
}

func insertUsagePlan(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, uuid.UUID) {
	t.Helper()

	ctx := context.Background()
	threadID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO threads (id, source, captured_at, captured_tz, trust, status)
		VALUES ($1, 'text', now(), 'Europe/London', 'trusted', 'received')
	`, threadID)
	require.NoError(t, err)

	messageID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, trigger, outcome)
		VALUES ($1, $2, 'agent', 'Look up ducks', 'thread', 'plan')
	`, messageID, threadID)
	require.NoError(t, err)

	planID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO plans (id, message_id, thread_id, summary, status)
		VALUES ($1, $2, $3, 'Look up ducks', 'finished')
	`, planID, messageID, threadID)
	require.NoError(t, err)

	return planID, threadID
}
