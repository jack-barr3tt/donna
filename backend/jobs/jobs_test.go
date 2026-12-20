package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

type pingArgs struct {
	Token string `json:"token"`
}

func (pingArgs) Kind() string { return "ping" }

type pingWorker struct {
	jobs.WorkerDefaults[pingArgs]
	got chan string
}

func (w *pingWorker) Work(_ context.Context, job *jobs.Job[pingArgs]) error {
	w.got <- job.Args.Token
	return nil
}

func TestInsertTxRollbackAndCommit(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	got := make(chan string, 1)
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, &pingWorker{got: got})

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
	if err := client.InsertTx(ctx, tx, pingArgs{Token: "rolled-back"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'token' = 'rolled-back'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rolled-back job count = %d, want 0", n)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.InsertTx(ctx, tx, pingArgs{Token: "committed"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if err := pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'token' = 'committed'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("committed job count = %d, want 1", n)
	}

	select {
	case token := <-got:
		if token != "committed" {
			t.Fatalf("worker token = %q", token)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not run committed job")
	}
}
