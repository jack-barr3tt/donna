package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, err)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	require.NoError(t, client.InsertTx(ctx, tx, pingArgs{Token: "rolled-back"}, nil))
	require.NoError(t, tx.Rollback(ctx))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'token' = 'rolled-back'`).Scan(&n))
	assert.Equal(t, 0, n)

	tx, err = pool.Begin(ctx)
	require.NoError(t, err)
	require.NoError(t, client.InsertTx(ctx, tx, pingArgs{Token: "committed"}, nil))
	require.NoError(t, tx.Commit(ctx))

	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'token' = 'committed'`).Scan(&n))
	assert.Equal(t, 1, n)

	select {
	case token := <-got:
		assert.Equal(t, "committed", token)
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not run committed job")
	}
}
