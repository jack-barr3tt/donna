package captures_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

func TestCreateRoutingAndIdempotency(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	t.Run("text enqueues triage", func(t *testing.T) {
		id := uuid.New()
		cap, created, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "text",
			Body:       "buy oat milk",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		if err != nil {
			t.Fatal(err)
		}
		if !created {
			t.Fatal("expected created")
		}
		if cap.Status != captures.StatusQueued {
			t.Fatalf("status = %s", cap.Status)
		}
		if n := jobCount(t, pool, id); n != 1 {
			t.Fatalf("jobs = %d, want 1", n)
		}

		again, created, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "text",
			Body:       "buy oat milk",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		if err != nil {
			t.Fatal(err)
		}
		if created {
			t.Fatal("second create should be idempotent")
		}
		if again.ID != id {
			t.Fatalf("id = %s", again.ID)
		}
		if n := jobCount(t, pool, id); n != 1 {
			t.Fatalf("jobs after retry = %d, want 1", n)
		}
		var capturesN int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, id).Scan(&capturesN); err != nil {
			t.Fatal(err)
		}
		if capturesN != 1 {
			t.Fatalf("captures = %d", capturesN)
		}
	})

	t.Run("voice empty body waits for transcript", func(t *testing.T) {
		id := uuid.New()
		cap, _, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "voice",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		if err != nil {
			t.Fatal(err)
		}
		if cap.Status != captures.StatusAwaitingTranscript {
			t.Fatalf("status = %s", cap.Status)
		}
		if n := jobCount(t, pool, id); n != 0 {
			t.Fatalf("jobs = %d, want 0", n)
		}
	})

	t.Run("image attachments wait for upload", func(t *testing.T) {
		id := uuid.New()
		cap, _, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "photo",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
			Attachments: []captures.Attachment{{
				ID:          uuid.New(),
				Kind:        "image",
				ContentType: "image/jpeg",
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if cap.Status != captures.StatusAwaitingAttachments {
			t.Fatalf("status = %s", cap.Status)
		}
		if n := jobCount(t, pool, id); n != 0 {
			t.Fatalf("jobs = %d, want 0", n)
		}
	})
}

func startService(t *testing.T, pool *pgxpool.Pool) (*captures.Service, *jobs.Client) {
	t.Helper()
	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, svc)
	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetJobs(client)
	return svc, client
}

func jobCount(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job WHERE args->>'capture_id' = $1
	`, id.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
