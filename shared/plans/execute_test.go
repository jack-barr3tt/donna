package plans_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/mocks"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestPlanWaitsUntilAllDecidedThenRunsApprovedConcurrently(t *testing.T) {
	env := startPlans(t, nil)
	id, callIDs := env.seedPlan(t, 3)

	env.decide(t, callIDs[0], true, "")
	env.decide(t, callIDs[1], true, "")

	cap, err := env.captures.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, captures.StatusAwaitingApproval, cap.Status)

	var started atomic.Int32

	release := make(chan struct{})

	env.executor.EXPECT().Call(mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, call tools.Call) (tools.Result, error) {
			started.Add(1)

			select {
			case <-release:
			case <-ctx.Done():
				return tools.Result{}, ctx.Err()
			}

			return tools.Result{Text: "ok " + call.Tool, Trust: tools.TrustTrusted}, nil
		},
	).Times(2)

	env.decide(t, callIDs[2], false, "leave this one")

	deadline := time.Now().Add(5 * time.Second)
	for started.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("started = %d, want 2 concurrent calls", started.Load())
		}

		time.Sleep(20 * time.Millisecond)
	}

	close(release)
	env.waitPlan(t, id, "finished")

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	require.NotNil(t, rounds[0].Plan)
	assert.Equal(t, "done", rounds[0].Plan.Calls[0].Status)
	assert.Equal(t, "done", rounds[0].Plan.Calls[1].Status)
	assert.Equal(t, "rejected", rounds[0].Plan.Calls[2].Status)
	require.NotNil(t, rounds[0].Plan.Calls[2].RejectReason)
	assert.Equal(t, "leave this one", *rounds[0].Plan.Calls[2].RejectReason)
}

func TestAllRejectedStartsExactlyOneRound(t *testing.T) {
	env := startPlans(t, nil)
	id, callIDs := env.seedPlan(t, 3)

	for _, callID := range callIDs {
		env.decide(t, callID, false, "no")
	}

	env.waitStatus(t, id, captures.StatusQueued)
	env.waitAgentJobs(t, id, 1)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.Equal(t, "finished", rounds[0].Plan.Status)
}

func TestSimultaneousSettlesStartOneRound(t *testing.T) {
	env := startPlans(t, testserver.New())
	id, callIDs := env.seedPlan(t, 3)

	var wg sync.WaitGroup

	errCh := make(chan error, len(callIDs))
	for _, callID := range callIDs {
		wg.Add(1)
		go func(callID uuid.UUID) {
			defer wg.Done()

			errCh <- env.approve(callID)
		}(callID)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err)
	}

	env.waitPlan(t, id, "finished")
	env.waitAgentJobs(t, id, 1)
	assert.Len(t, env.pond.Ducks(), 3)
}

func TestFailedCallStillFinishesPlan(t *testing.T) {
	env := startPlans(t, nil)
	id, callIDs := env.seedPlan(t, 2)

	env.executor.EXPECT().Call(mock.Anything, mock.Anything).Return(
		tools.Result{}, &tools.CallError{Kind: tools.FailureTool, Err: assert.AnError},
	).Once()
	env.executor.EXPECT().Call(mock.Anything, mock.Anything).Return(
		tools.Result{Text: "ok", Trust: tools.TrustTrusted}, nil,
	).Once()

	env.decide(t, callIDs[0], true, "")
	env.decide(t, callIDs[1], true, "")
	env.waitPlan(t, id, "finished")
	env.waitAgentJobs(t, id, 1)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)

	statuses := []string{rounds[0].Plan.Calls[0].Status, rounds[0].Plan.Calls[1].Status}
	assert.Contains(t, statuses, "failed")
	assert.Contains(t, statuses, "done")
}

func TestCrashLeavesCallUnknownAndDoesNotRerun(t *testing.T) {
	env := startPlans(t, nil)
	id, callIDs := env.seedPlan(t, 1)

	_, err := env.pool.Exec(context.Background(), `
		UPDATE tool_calls SET status = 'executing', executed_at = now() WHERE id = $1
	`, callIDs[0])
	require.NoError(t, err)
	_, err = env.pool.Exec(context.Background(), `UPDATE plans SET status = 'executing' WHERE capture_id = $1`, id)
	require.NoError(t, err)
	_, err = env.pool.Exec(context.Background(), `UPDATE captures SET status = 'executing' WHERE id = $1`, id)
	require.NoError(t, err)

	tx, err := env.pool.Begin(context.Background())
	require.NoError(t, err)
	require.NoError(t, env.jobs.InsertTx(context.Background(), tx, jobs.ExecuteCallArgs{CallID: callIDs[0]}, jobs.ExecuteInsertOpts()))
	require.NoError(t, tx.Commit(context.Background()))

	env.waitPlan(t, id, "finished")
	env.waitAgentJobs(t, id, 1)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, "unknown", rounds[0].Plan.Calls[0].Status)
	require.NotNil(t, rounds[0].Plan.Calls[0].Error)
	assert.Contains(t, *rounds[0].Plan.Calls[0].Error, "crash")
	env.executor.AssertNotCalled(t, "Call", mock.Anything, mock.Anything)
}

func TestPlannedFileHandleExecutesWithoutLeakingBytes(t *testing.T) {
	pond := testserver.New()
	env := startPlans(t, pond)

	attSvc, err := attachments.New(env.pool, env.captures, attachments.Options{
		Store:    attachments.NewMemoryStore(),
		MaxBytes: 1 << 20,
	})
	require.NoError(t, err)

	httpSrv := httptest.NewServer(pond.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{
		ResultMaxTokens: 2000,
		ReconnectEvery:  50 * time.Millisecond,
		Files:           tools.CaptureFiles(attSvc),
	})
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: map[string]tools.Allow{
			testserver.ToolPhoto: {Access: "impure", Approval: "manual"},
		},
	}))
	require.NoError(t, cat.Start(context.Background()))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	env.plans.SetExecutor(cat.Executor())
	env.plans.SetCatalogue(cat)

	captureID := uuid.New()
	attID := uuid.New()
	_, _, err = env.captures.Create(context.Background(), captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		Body:       "gift idea",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Trust:      "trusted",
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "file", ContentType: "text/plain",
		}},
	})
	require.NoError(t, err)

	payload := []byte("a longer photo payload")
	_, err = attSvc.Upload(context.Background(), attID, captureID, "text/plain", bytes.NewReader(payload), int64(len(payload)))
	require.NoError(t, err)

	_, err = env.pool.Exec(context.Background(), `UPDATE captures SET status = 'awaiting_approval' WHERE id = $1`, captureID)
	require.NoError(t, err)

	runID := uuid.New()
	_, err = env.pool.Exec(context.Background(), `
		INSERT INTO agent_runs (id, capture_id, round, trigger, outcome, summary)
		VALUES ($1, $2, 1, 'capture', 'plan', 'Attach photo')
	`, runID, captureID)
	require.NoError(t, err)

	planID := uuid.New()
	_, err = env.pool.Exec(context.Background(), `
		INSERT INTO plans (id, run_id, capture_id, summary, status)
		VALUES ($1, $2, $3, 'Attach photo', 'awaiting_approval')
	`, planID, runID, captureID)
	require.NoError(t, err)

	callID := uuid.New()
	args := `{"name":"Ada","file":"` + attID.String() + `"}`
	_, err = env.pool.Exec(context.Background(), `
		INSERT INTO tool_calls (id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status)
		VALUES ($1, $2, $3, $4, 0, 'pond', 'duck_photo', $5, 'Attach the photo', 'proposed')
	`, callID, runID, planID, captureID, args)
	require.NoError(t, err)

	listed, err := env.plans.ListAwaiting(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, listed)
	require.NotEmpty(t, listed[0].Calls)
	assert.JSONEq(t, args, string(listed[0].Calls[0].Arguments))
	assert.NotContains(t, string(listed[0].Calls[0].Arguments), "a longer photo payload")

	env.decide(t, callID, true, "")
	env.waitPlan(t, captureID, "finished")

	rounds, err := env.plans.RoundsByCapture(context.Background(), captureID)
	require.NoError(t, err)
	require.NotNil(t, rounds[0].Plan)
	assert.Equal(t, "done", rounds[0].Plan.Calls[0].Status)
	require.NotNil(t, rounds[0].Plan.Calls[0].Result)
	assert.Contains(t, *rounds[0].Plan.Calls[0].Result, "22 byte photo")
	assert.NotContains(t, *rounds[0].Plan.Calls[0].Result, "/uploads/")
	assert.NotContains(t, *rounds[0].Plan.Calls[0].Result, "a longer photo payload")
	assert.JSONEq(t, args, string(rounds[0].Plan.Calls[0].Arguments))
	require.Len(t, pond.Photos(), 1)
	assert.Equal(t, payload, pond.Photos()[0])
}

func TestDecideTwiceOrAfterExecutionIsInvalid(t *testing.T) {
	env := startPlans(t, testserver.New())
	_, callIDs := env.seedPlan(t, 1)

	env.decide(t, callIDs[0], true, "")
	err := env.approve(callIDs[0])
	require.ErrorIs(t, err, plans.ErrInvalidState)
}

func TestDismissCancelsUndecidedCalls(t *testing.T) {
	env := startPlans(t, testserver.New())
	id, callIDs := env.seedPlan(t, 2)
	env.decide(t, callIDs[0], true, "")

	tx, err := env.pool.Begin(context.Background())
	require.NoError(t, err)
	require.NoError(t, env.plans.DismissTx(context.Background(), tx, id))
	require.NoError(t, tx.Commit(context.Background()))

	cap, err := env.captures.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, captures.StatusDismissed, cap.Status)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, "cancelled", rounds[0].Plan.Status)
	assert.Equal(t, "cancelled", rounds[0].Plan.Calls[0].Status)
	assert.Equal(t, "cancelled", rounds[0].Plan.Calls[1].Status)
}

func TestDismissRefusedWhileExecuting(t *testing.T) {
	env := startPlans(t, nil)
	id, _ := env.seedPlan(t, 1)
	_, err := env.pool.Exec(context.Background(), `UPDATE captures SET status = 'executing' WHERE id = $1`, id)
	require.NoError(t, err)

	tx, err := env.pool.Begin(context.Background())
	require.NoError(t, err)
	err = env.plans.DismissTx(context.Background(), tx, id)
	require.ErrorIs(t, err, captures.ErrIllegalTransition)
	require.NoError(t, tx.Rollback(context.Background()))
}

type planEnv struct {
	pool     *pgxpool.Pool
	captures *captures.Service
	plans    *plans.Service
	jobs     *jobs.Client
	pond     *testserver.Server
	executor *mocks.Executor
}

func startPlans(t *testing.T, pond *testserver.Server) *planEnv {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := captures.New(pool, nil)
	planSvc := plans.New(pool, svc)
	planSvc.SetClarifications(clarifications.New(pool, svc))

	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	plans.AddWorker(workers, planSvc)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)
	planSvc.SetJobs(client)

	env := &planEnv{pool: pool, captures: svc, plans: planSvc, jobs: client, pond: pond}
	if pond != nil {
		httpSrv := httptest.NewServer(pond.Handler())
		t.Cleanup(httpSrv.Close)

		cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
		require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
			Name:  testserver.ServerName,
			URL:   httpSrv.URL,
			Trust: "trusted",
			Note:  testserver.ServerNote,
			Tools: map[string]tools.Allow{
				testserver.ToolSearch:   {Access: "pure"},
				testserver.ToolCount:    {Access: "pure"},
				testserver.ToolSighting: {Access: "pure"},
				testserver.ToolAdd:      {Access: "impure", Approval: "manual"},
				testserver.ToolRemove:   {Access: "impure", Approval: "manual"},
			},
		}))
		require.NoError(t, cat.Start(ctx))
		t.Cleanup(func() { require.NoError(t, cat.Close()) })
		planSvc.SetExecutor(cat.Executor())
		planSvc.SetCatalogue(cat)
	} else {
		env.executor = mocks.NewExecutor(t)
		planSvc.SetExecutor(env.executor)
	}

	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	return env
}

func (e *planEnv) seedPlan(t *testing.T, n int) (uuid.UUID, []uuid.UUID) {
	t.Helper()

	ctx := context.Background()
	captureID := uuid.New()
	_, _, err := e.captures.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "text",
		Body:       "add ducks",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)

	_, err = e.pool.Exec(ctx, `UPDATE captures SET status = 'awaiting_approval' WHERE id = $1`, captureID)
	require.NoError(t, err)

	runID := uuid.New()
	_, err = e.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, capture_id, round, trigger, outcome, summary)
		VALUES ($1, $2, 1, 'capture', 'plan', 'Add ducks')
	`, runID, captureID)
	require.NoError(t, err)

	planID := uuid.New()
	_, err = e.pool.Exec(ctx, `
		INSERT INTO plans (id, run_id, capture_id, summary, status)
		VALUES ($1, $2, $3, 'Add ducks', 'awaiting_approval')
	`, planID, runID, captureID)
	require.NoError(t, err)

	ids := make([]uuid.UUID, n)
	for i := 0; i < n; i++ {
		ids[i] = uuid.New()
		_, err = e.pool.Exec(ctx, `
			INSERT INTO tool_calls (id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status)
			VALUES ($1, $2, $3, $4, $5, 'pond', 'duck_add', $6, $7, 'proposed')
		`, ids[i], runID, planID, captureID, i, `{"name":"Duck"}`, "Add a duck")
		require.NoError(t, err)
	}

	return captureID, ids
}

func (e *planEnv) decide(t *testing.T, callID uuid.UUID, approve bool, reason string) {
	t.Helper()

	tx, err := e.pool.Begin(context.Background())
	require.NoError(t, err)

	if approve {
		require.NoError(t, e.plans.ApproveTx(context.Background(), tx, callID))
	} else {
		require.NoError(t, e.plans.RejectTx(context.Background(), tx, callID, reason))
	}

	require.NoError(t, tx.Commit(context.Background()))
}

func (e *planEnv) approve(callID uuid.UUID) error {
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if err := e.plans.ApproveTx(context.Background(), tx, callID); err != nil {
		return err
	}

	return tx.Commit(context.Background())
}

func (e *planEnv) waitStatus(t *testing.T, id uuid.UUID, want captures.Status) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		cap, err := e.captures.Get(context.Background(), id)
		require.NoError(t, err)

		if cap.Status == want {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("status = %s, want %s", cap.Status, want)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func (e *planEnv) waitPlan(t *testing.T, captureID uuid.UUID, want string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		rounds, err := e.plans.RoundsByCapture(context.Background(), captureID)
		require.NoError(t, err)

		if len(rounds) == 1 && rounds[0].Plan != nil && rounds[0].Plan.Status == want {
			return
		}

		if time.Now().After(deadline) {
			status := ""
			if len(rounds) == 1 && rounds[0].Plan != nil {
				status = rounds[0].Plan.Status
			}

			t.Fatalf("plan status = %s, want %s", status, want)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func (e *planEnv) waitAgentJobs(t *testing.T, captureID uuid.UUID, want int) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		var n int

		err := e.pool.QueryRow(context.Background(), `
			SELECT count(*) FROM river.river_job
			WHERE kind = 'agent' AND args->>'capture_id' = $1 AND args->>'trigger' = 'plan_finished'
		`, captureID.String()).Scan(&n)
		require.NoError(t, err)

		if n == want {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("plan_finished jobs = %d, want %d", n, want)
		}

		time.Sleep(50 * time.Millisecond)
	}
}
