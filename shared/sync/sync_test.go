package sync_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/followups"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestPushIdempotentAndRejectedDoesNotStopBatch(t *testing.T) {
	svc, _, pool := startSync(t)
	ctx := context.Background()

	createID := uuid.New()
	missingID := uuid.New()
	ops := []syncsvc.Op{
		{
			OpID:       uuid.New(),
			Type:       "capture.dismiss",
			ClientTime: time.Now().UTC().Format(time.RFC3339),
			Payload:    mustJSON(t, map[string]any{"id": missingID.String()}),
		},
		{
			OpID:       uuid.New(),
			Type:       "capture.create",
			ClientTime: time.Now().UTC().Format(time.RFC3339),
			Payload: mustJSON(t, map[string]any{
				"id":          createID.String(),
				"source":      "text",
				"body":        "call the dentist",
				"captured_at": time.Now().UTC().Format(time.RFC3339),
				"captured_tz": "Europe/London",
			}),
		},
	}

	first, err := svc.Push(ctx, ops)
	require.NoError(t, err)
	require.Len(t, first, 2)
	assert.Equal(t, syncsvc.StatusRejected, first[0].Status)
	assert.Equal(t, syncsvc.ReasonUnknownReference, first[0].Reason)
	assert.Equal(t, syncsvc.StatusApplied, first[1].Status)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, createID).Scan(&n))
	assert.Equal(t, 1, n)

	second, err := svc.Push(ctx, ops)
	require.NoError(t, err)

	for i, res := range second {
		assert.Equal(t, syncsvc.StatusDuplicate, res.Status)
		require.NotNil(t, res.Original)
		assert.Equal(t, first[i].Status, res.Original.Status)
		assert.Equal(t, first[i].Reason, res.Original.Reason)
	}

	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, createID).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestPullPaginationIncludesTombstones(t *testing.T) {
	svc, capSvc, pool := startSync(t)
	ctx := context.Background()

	ids := make([]uuid.UUID, 3)
	for i := range ids {
		ids[i] = uuid.New()
		_, _, err := capSvc.Create(ctx, captures.CreateInput{
			ID:         ids[i],
			Source:     "text",
			Body:       "item",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		require.NoError(t, err)
	}

	_, err := pool.Exec(ctx, `UPDATE captures SET deleted_at = now() WHERE id = $1`, ids[1])
	require.NoError(t, err)

	seen := map[uuid.UUID]syncsvc.CaptureRecord{}

	var since int64
	for {
		page, err := svc.Pull(ctx, since, 1)
		require.NoError(t, err)

		for _, raw := range page.Records {
			rec := raw.(syncsvc.CaptureRecord)
			_, dup := seen[rec.ID]
			assert.Falsef(t, dup, "%s", rec.ID)
			seen[rec.ID] = rec
		}

		if !page.HasMore {
			assert.GreaterOrEqual(t, page.Next, since)
			break
		}

		require.Greater(t, page.Next, since)
		since = page.Next
	}

	assert.Len(t, seen, 3)
	tomb := seen[ids[1]]
	assert.NotNil(t, tomb.DeletedAt)
}

func TestPullDoesNotSkipOutOfOrderCommit(t *testing.T) {
	svc, _, pool := startSync(t)
	ctx := context.Background()

	txA, err := pool.Begin(ctx)
	require.NoError(t, err)

	defer func() { _ = txA.Rollback(ctx) }()

	idA := uuid.New()

	var seqA int64
	require.NoError(t, txA.QueryRow(ctx, `
		INSERT INTO captures (
			id, source, body, captured_at, captured_tz, trust, status
		) VALUES ($1, 'text', 'first writer', $2, 'Europe/London', 'trusted', 'queued')
		RETURNING seq
	`, idA, time.Now()).Scan(&seqA))

	txB, err := pool.Begin(ctx)
	require.NoError(t, err)

	idB := uuid.New()

	var seqB int64
	require.NoError(t, txB.QueryRow(ctx, `
		INSERT INTO captures (
			id, source, body, captured_at, captured_tz, trust, status
		) VALUES ($1, 'text', 'second writer', $2, 'Europe/London', 'trusted', 'queued')
		RETURNING seq
	`, idB, time.Now()).Scan(&seqB))
	assert.Greater(t, seqB, seqA)
	require.NoError(t, txB.Commit(ctx))

	mid, err := svc.Pull(ctx, 0, 500)
	require.NoError(t, err)

	for _, raw := range mid.Records {
		rec := raw.(syncsvc.CaptureRecord)
		assert.NotEqual(t, idB, rec.ID)
	}

	require.NoError(t, txA.Commit(ctx))

	seen := map[uuid.UUID]bool{}

	var since int64
	for {
		page, err := svc.Pull(ctx, since, 500)
		require.NoError(t, err)

		for _, raw := range page.Records {
			rec := raw.(syncsvc.CaptureRecord)
			seen[rec.ID] = true
		}

		if !page.HasMore {
			break
		}

		since = page.Next
	}

	assert.True(t, seen[idA])
	assert.True(t, seen[idB])
}

func TestCaptureTranscriptDismissRequeue(t *testing.T) {
	svc, capSvc, _ := startSync(t)
	ctx := context.Background()

	id := uuid.New()
	_, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         id,
		Source:     "voice",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)

	results, err := svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "capture.transcript",
		ClientTime: time.Now().UTC().Format(time.RFC3339),
		Payload:    mustJSON(t, map[string]any{"id": id.String(), "body": "buy oat milk"}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)

	cap, err := capSvc.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, captures.StatusQueued, cap.Status)
	assert.Equal(t, "buy oat milk", cap.Body)

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "capture.dismiss",
		ClientTime: time.Now().UTC().Format(time.RFC3339),
		Payload:    mustJSON(t, map[string]any{"id": id.String()}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "capture.requeue",
		ClientTime: time.Now().UTC().Format(time.RFC3339),
		Payload:    mustJSON(t, map[string]any{"id": id.String(), "note": "try again"}),
	}})
	require.NoError(t, err)
	assert.Equal(t, syncsvc.StatusApplied, results[0].Status)
}

func startSync(t *testing.T) (*syncsvc.Service, *captures.Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.Open(t)
	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	capSvc.SetJobs(client)
	planSvc := plans.New(pool, capSvc)
	planSvc.SetJobs(client)

	clarifySvc := clarifications.New(pool, capSvc)
	planSvc.SetClarifications(clarifySvc)

	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, capSvc)
	syncsvc.RegisterAttachments(reg)
	syncsvc.RegisterAgent(reg)
	syncsvc.RegisterPlans(reg, planSvc)
	syncsvc.RegisterClarifications(reg, clarifySvc)
	syncsvc.RegisterMemory(reg, memory.New(pool, memory.Options{TopK: 15, PinnedTokenBudget: 1500}))
	followSvc := followups.New(pool, capSvc, followups.Options{MaxChainDepth: 3, MaxDelay: 2160 * time.Hour})
	followSvc.SetJobs(client)
	syncsvc.RegisterFollowups(reg, followSvc)

	return syncsvc.New(pool, reg, 100, 500), capSvc, pool
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()

	b, err := json.Marshal(v)
	require.NoError(t, err)

	return b
}
