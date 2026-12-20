package sync_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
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
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 {
		t.Fatalf("results = %d", len(first))
	}
	if first[0].Status != syncsvc.StatusRejected || first[0].Reason != syncsvc.ReasonUnknownReference {
		t.Fatalf("first = %+v", first[0])
	}
	if first[1].Status != syncsvc.StatusApplied {
		t.Fatalf("second = %+v", first[1])
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, createID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("captures = %d", n)
	}

	second, err := svc.Push(ctx, ops)
	if err != nil {
		t.Fatal(err)
	}
	for i, res := range second {
		if res.Status != syncsvc.StatusDuplicate {
			t.Fatalf("retry %d status = %s", i, res.Status)
		}
		if res.Original == nil {
			t.Fatalf("retry %d missing original result", i)
		}
		if res.Original.Status != first[i].Status || res.Original.Reason != first[i].Reason {
			t.Fatalf("retry %d original = %+v, want %+v", i, res.Original, first[i].Result)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, createID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("captures after retry = %d", n)
	}
}

func TestPullPaginationIncludesTombstones(t *testing.T) {
	svc, capSvc, pool := startSync(t)
	ctx := context.Background()

	ids := make([]uuid.UUID, 3)
	for i := range ids {
		ids[i] = uuid.New()
		if _, _, err := capSvc.Create(ctx, captures.CreateInput{
			ID:         ids[i],
			Source:     "text",
			Body:       "item",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE captures SET deleted_at = now() WHERE id = $1`, ids[1]); err != nil {
		t.Fatal(err)
	}

	seen := map[uuid.UUID]syncsvc.CaptureRecord{}
	var since int64
	for {
		page, err := svc.Pull(ctx, since, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range page.Records {
			rec := raw.(syncsvc.CaptureRecord)
			if _, dup := seen[rec.ID]; dup {
				t.Fatalf("duplicate pull of %s", rec.ID)
			}
			seen[rec.ID] = rec
		}
		if !page.HasMore {
			if page.Next < since {
				t.Fatalf("next %d < since %d", page.Next, since)
			}
			break
		}
		if page.Next <= since {
			t.Fatalf("cursor did not advance: since=%d next=%d", since, page.Next)
		}
		since = page.Next
	}
	if len(seen) != 3 {
		t.Fatalf("pulled %d captures, want 3", len(seen))
	}
	tomb := seen[ids[1]]
	if tomb.DeletedAt == nil {
		t.Fatal("tombstone missing deleted_at")
	}
}

func TestPullDoesNotSkipOutOfOrderCommit(t *testing.T) {
	svc, _, pool := startSync(t)
	ctx := context.Background()

	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txA.Rollback(ctx) }()

	idA := uuid.New()
	var seqA int64
	if err := txA.QueryRow(ctx, `
		INSERT INTO captures (
			id, source, body, captured_at, captured_tz, trust, status
		) VALUES ($1, 'text', 'first writer', $2, 'Europe/London', 'trusted', 'queued')
		RETURNING seq
	`, idA, time.Now()).Scan(&seqA); err != nil {
		t.Fatal(err)
	}

	txB, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	idB := uuid.New()
	var seqB int64
	if err := txB.QueryRow(ctx, `
		INSERT INTO captures (
			id, source, body, captured_at, captured_tz, trust, status
		) VALUES ($1, 'text', 'second writer', $2, 'Europe/London', 'trusted', 'queued')
		RETURNING seq
	`, idB, time.Now()).Scan(&seqB); err != nil {
		t.Fatal(err)
	}
	if seqB <= seqA {
		t.Fatalf("seqB %d, want > seqA %d", seqB, seqA)
	}
	if err := txB.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	mid, err := svc.Pull(ctx, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range mid.Records {
		rec := raw.(syncsvc.CaptureRecord)
		if rec.ID == idB {
			t.Fatal("pull returned the later seq while the earlier transaction was still open")
		}
	}

	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	seen := map[uuid.UUID]bool{}
	var since int64
	for {
		page, err := svc.Pull(ctx, since, 500)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range page.Records {
			rec := raw.(syncsvc.CaptureRecord)
			seen[rec.ID] = true
		}
		if !page.HasMore {
			break
		}
		since = page.Next
	}
	if !seen[idA] || !seen[idB] {
		t.Fatalf("missed a row after out-of-order commit: A=%v B=%v", seen[idA], seen[idB])
	}
}

func TestCaptureTranscriptDismissRequeue(t *testing.T) {
	svc, capSvc, _ := startSync(t)
	ctx := context.Background()

	id := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         id,
		Source:     "voice",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	}); err != nil {
		t.Fatal(err)
	}

	results, err := svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "capture.transcript",
		ClientTime: time.Now().UTC().Format(time.RFC3339),
		Payload:    mustJSON(t, map[string]any{"id": id.String(), "body": "buy oat milk"}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != syncsvc.StatusApplied {
		t.Fatalf("transcript = %+v", results[0])
	}
	cap, err := capSvc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if cap.Status != captures.StatusQueued || cap.Body != "buy oat milk" {
		t.Fatalf("after transcript: %+v", cap)
	}

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "capture.dismiss",
		ClientTime: time.Now().UTC().Format(time.RFC3339),
		Payload:    mustJSON(t, map[string]any{"id": id.String()}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != syncsvc.StatusApplied {
		t.Fatalf("dismiss = %+v", results[0])
	}

	results, err = svc.Push(ctx, []syncsvc.Op{{
		OpID:       uuid.New(),
		Type:       "capture.requeue",
		ClientTime: time.Now().UTC().Format(time.RFC3339),
		Payload:    mustJSON(t, map[string]any{"id": id.String(), "note": "try again"}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != syncsvc.StatusApplied {
		t.Fatalf("requeue = %+v", results[0])
	}
}

func startSync(t *testing.T) (*syncsvc.Service, *captures.Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.Open(t)
	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, capSvc)
	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	capSvc.SetJobs(client)
	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, capSvc)
	syncsvc.RegisterAttachments(reg)
	return syncsvc.New(pool, reg, 100, 500), capSvc, pool
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
