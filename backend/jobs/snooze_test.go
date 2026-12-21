package jobs_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	chat, err := inference.NewChat(config.LLM{
		BaseURL: "http://" + addr + "/v1",
		Model:   "bonsai-27b",
		Timeout: time.Second,
	}, "")
	require.NoError(t, err)

	pool := testdb.Open(t)
	ctx := context.Background()
	ran := make(chan error, 1)
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, &unavailableWorker{chat: chat, ran: ran})

	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		assert.NoError(t, client.Stop(stopCtx))
	})

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	require.NoError(t, client.InsertTx(ctx, tx, unavailableArgs{Token: "snooze-me"}, nil))
	require.NoError(t, tx.Commit(ctx))

	select {
	case err := <-ran:
		require.Error(t, err)
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not run")
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		var state string
		var attempt int
		err := pool.QueryRow(ctx, `SELECT state, attempt FROM river.river_job WHERE args->>'token' = 'snooze-me'`).Scan(&state, &attempt)
		require.NoError(t, err)
		if state == "scheduled" {
			assert.Equal(t, 0, attempt)
			return
		}
		require.NotEqual(t, "retryable", state)
		require.NotEqual(t, "discarded", state)
		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
