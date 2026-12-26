package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

var errRollback = errors.New("rollback")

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

func TestInsertRollbackAndCommit(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	got := make(chan string, 1)
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, &pingWorker{got: got})

	client, err := jobs.New(pool, workers, jobs.Options{FetchPollInterval: 100 * time.Millisecond})
	require.NoError(t, err)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	st := store.New(pool)
	err = st.WithTx(ctx, func(st *store.Store) error {
		if err := client.Insert(ctx, st, pingArgs{Token: "rolled-back"}, nil); err != nil {
			return err
		}

		return errRollback
	})
	require.ErrorIs(t, err, errRollback)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'token' = 'rolled-back'`).Scan(&n))
	assert.Equal(t, 0, n)

	require.NoError(t, st.WithTx(ctx, func(st *store.Store) error {
		return client.Insert(ctx, st, pingArgs{Token: "committed"}, nil)
	}))

	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'token' = 'committed'`).Scan(&n))
	assert.Equal(t, 1, n)

	select {
	case token := <-got:
		assert.Equal(t, "committed", token)
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not run committed job")
	}
}
