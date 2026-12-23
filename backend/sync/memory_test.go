package sync_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/memory"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

func TestMemoryOpsLastWriteWinsAndPull(t *testing.T) {
	svc, _, pool := startSync(t)
	ctx := context.Background()
	mem := memory.New(pool, memory.Options{TopK: 15, PinnedTokenBudget: 1500})

	created, err := mem.Create(ctx, memory.CreateInput{
		Subject: "Home", Content: "Lives in Manchester.",
		ClientTime: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), Confirmed: true,
	})
	require.NoError(t, err)

	results, err := svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "memory.update",
		ClientTime: "2026-12-21T10:00:00Z",
		Payload:    mustJSON(t, map[string]any{"id": created.ID.String(), "content": "Lives in York."}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "memory.update",
		ClientTime: "2026-12-20T12:00:00Z",
		Payload:    mustJSON(t, map[string]any{"id": created.ID.String(), "content": "Lives in Leeds."}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)

	got, err := mem.Get(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Lives in York.", got.Content)

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "memory.pin",
		ClientTime: "2026-12-22T10:00:00Z",
		Payload:    mustJSON(t, map[string]any{"id": created.ID.String(), "pinned": true}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)

	page, err := svc.Pull(ctx, 0, 500)
	require.NoError(t, err)

	var sawMemory bool

	for _, rec := range page.Records {
		body, ok := rec.(syncsvc.MemoryRecord)
		if ok && body.ID == created.ID {
			sawMemory = true

			assert.True(t, body.Pinned)
			assert.Equal(t, "Lives in York.", body.Content)
		}
	}

	assert.True(t, sawMemory)
}
