package jobs_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

type unavailableArgs struct {
	Token string `json:"token"`
}

func (unavailableArgs) Kind() string { return "unavailable_probe" }

type unavailableWorker struct {
	jobs.WorkerDefaults[unavailableArgs]
	chat *inference.Client
	ran  chan error
}

func (w *unavailableWorker) Work(ctx context.Context, job *jobs.Job[unavailableArgs]) error {
	err := w.chat.Probe(ctx)
	if err == nil {
		err = errors.New("expected probe to fail")
	}
	out := jobs.SnoozeIfUnavailable(job, err)
	select {
	case w.ran <- out:
	default:
	}
	return out
}

func TestSnoozeIfUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	chat, err := inference.NewChat(config.LLM{
		BaseURL: "http://" + addr + "/v1",
		Model:   "bonsai-27b",
		Timeout: time.Second,
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	pool := testdb.Open(t)
	ctx := context.Background()
	ran := make(chan error, 1)
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, &unavailableWorker{chat: chat, ran: ran})

	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Stop(stopCtx); err != nil {
			t.Errorf("stop: %v", err)
		}
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.InsertTx(ctx, tx, unavailableArgs{Token: "snooze-me"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-ran:
		if err == nil {
			t.Fatal("worker returned nil")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not run")
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		var state string
		var attempt int
		err := pool.QueryRow(ctx, `SELECT state, attempt FROM river.river_job WHERE args->>'token' = 'snooze-me'`).Scan(&state, &attempt)
		if err != nil {
			t.Fatal(err)
		}
		if state == "scheduled" {
			if attempt != 0 {
				t.Fatalf("attempt = %d, want 0 after snooze", attempt)
			}
			return
		}
		if state == "retryable" || state == "discarded" {
			t.Fatalf("job state = %s, want scheduled (snoozed)", state)
		}
		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
