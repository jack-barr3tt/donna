package jobs_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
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

	chat, err := inference.NewChat(inference.ChatConfig{
		BaseURL: "http://" + addr + "/v1",
		Model:   "chat-model",
		Timeout: time.Second,
	}, "")
	require.NoError(t, err)

	pool := testdb.Open(t)
	ctx := context.Background()
	ran := make(chan error, 1)
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, &unavailableWorker{chat: chat, ran: ran})

	client, err := jobs.New(pool, workers, jobs.Options{FetchPollInterval: 100 * time.Millisecond})
	require.NoError(t, err)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	require.NoError(t, store.New(pool).WithTx(ctx, func(st *store.Store) error {
		return client.Insert(ctx, st, unavailableArgs{Token: "snooze-me"}, nil)
	}))

	select {
	case err := <-ran:
		require.Error(t, err)
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not run")
	}

	deadline := time.Now().Add(10 * time.Second)

	for {
		var (
			state   string
			attempt int
		)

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
