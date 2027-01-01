package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestInferenceUsageAggregatesRange(t *testing.T) {
	pool := testdb.Open(t)
	st := store.New(pool)
	ctx := context.Background()

	threadID := uuid.New()
	require.NoError(t, st.InsertInferenceCall(ctx, store.InferenceCallInsert{
		Kind: "chat", Purpose: "agent_turn", Model: "chat-a",
		PromptTokens: 10, CompletionTokens: 4, TotalTokens: 14, OK: true, ThreadID: &threadID,
	}))
	require.NoError(t, st.InsertInferenceCall(ctx, store.InferenceCallInsert{
		Kind: "embedding", Purpose: "memory_query_embed", Model: "embed-a",
		PromptTokens: 3, TotalTokens: 3, OK: true,
	}))

	from := time.Now().UTC().Add(-time.Hour)
	to := time.Now().UTC().Add(time.Hour)

	totals, err := st.InferenceUsageTotals(ctx, from, to)
	require.NoError(t, err)
	assert.Equal(t, 2, totals.Calls)
	assert.Equal(t, 17, totals.TotalTokens)

	byPurpose, err := st.InferenceUsageByPurpose(ctx, from, to)
	require.NoError(t, err)
	require.Len(t, byPurpose, 2)
	assert.Equal(t, "agent_turn", byPurpose[0].Name)
	assert.Equal(t, 14, byPurpose[0].TotalTokens)

	series, err := st.InferenceUsageSeries(ctx, from, to, "hour")
	require.NoError(t, err)
	require.NotEmpty(t, series)

	recent, err := st.ListRecentInferenceCalls(ctx, from, to, 50, nil)
	require.NoError(t, err)
	require.Len(t, recent, 2)
	purposes := []string{recent[0].Purpose, recent[1].Purpose}
	assert.ElementsMatch(t, []string{"agent_turn", "memory_query_embed"}, purposes)
}
