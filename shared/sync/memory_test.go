package sync_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/memory"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
)

func TestMemoryOpsLastWriteWinsAndPull(t *testing.T) {
	svc, _, pool := startSync(t)
	ctx := context.Background()
	mem := memory.New(pool, memory.Options{TopK: 15})

	created, err := mem.Create(ctx, memory.CreateInput{
		Content:    "The user lives in Manchester.",
		ClientTime: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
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

	page, err := svc.Pull(ctx, 0, 500)
	require.NoError(t, err)

	var sawMemory bool

	for _, rec := range page.Records {
		body, ok := rec.(syncsvc.MemoryRecord)
		if ok && body.ID == created.ID {
			sawMemory = true

			assert.Equal(t, "Lives in York.", body.Content)
		}
	}

	assert.True(t, sawMemory)
}

func TestMemoryLinkDeleteTombstonesAndPulls(t *testing.T) {
	svc, _, pool := startSync(t)
	ctx := context.Background()
	mem := memory.New(pool, memory.Options{TopK: 15})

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

	results, err := svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "memory_link.delete",
		ClientTime: "2026-12-21T10:00:00Z",
		Payload:    mustJSON(t, map[string]any{"id": link.ID.String()}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)

	got, err := mem.Get(ctx, priya.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Linked)

	page, err := svc.Pull(ctx, 0, 500)
	require.NoError(t, err)

	var sawDeleted bool

	for _, rec := range page.Records {
		body, ok := rec.(syncsvc.MemoryLinkRecord)
		if ok && body.ID == link.ID {
			sawDeleted = true

			require.NotNil(t, body.DeletedAt)
		}
	}

	assert.True(t, sawDeleted)

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "memory_link.delete",
		ClientTime: "2026-12-21T11:00:00Z",
		Payload:    mustJSON(t, map[string]any{"id": link.ID.String()}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusRejected, results[0].Status)
	assert.Equal(t, syncsvc.ReasonUnknownReference, results[0].Reason)
}
