package agent_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/agent"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
	"github.com/jack-barr3tt/donna/backend/plans"
)

func TestPlaceholderFinishesCapture(t *testing.T) {
	env := startAgent(t)
	id := env.createCapture(t, "call the dentist")
	env.waitStatus(t, id, captures.StatusNoAction)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.Equal(t, "done", rounds[0].Run.Outcome)
	assert.Equal(t, "The agent loop is not running yet.", rounds[0].Run.Summary)
	assert.Equal(t, "triage", rounds[0].Run.PromptName)
	assert.NotEmpty(t, rounds[0].Run.PromptVersion)
	assert.Equal(t, "fake-model", rounds[0].Run.Model)
	assert.Nil(t, rounds[0].Plan)
}

func TestRequeueRunsAnotherRound(t *testing.T) {
	env := startAgent(t)
	id := env.createCapture(t, "call the dentist")
	env.waitStatus(t, id, captures.StatusNoAction)
	env.waitJobState(t, id, "completed")

	require.NoError(t, env.captures.Requeue(context.Background(), id, "look again"))
	deadline := time.Now().Add(10 * time.Second)
	for {
		rounds, err := env.plans.RoundsByCapture(context.Background(), id)
		require.NoError(t, err)
		cap, err := env.captures.Get(context.Background(), id)
		require.NoError(t, err)
		if len(rounds) == 2 && cap.Status == captures.StatusNoAction {
			assert.Equal(t, "requeue", rounds[1].Run.Trigger)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("rounds = %d, status = %s, want 2 rounds and no_action", len(rounds), cap.Status)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestAgentSnoozesWhenChatUnavailable(t *testing.T) {
	env := startAgent(t)
	env.chat.ProbeErr = fmt.Errorf("%w: down", inference.ErrUnavailable)

	id := env.createCapture(t, "call the dentist")
	deadline := time.Now().Add(10 * time.Second)
	for {
		var state string
		var attempt int
		err := env.pool.QueryRow(context.Background(), `SELECT state, attempt FROM river.river_job WHERE args->>'capture_id' = $1`, id.String()).Scan(&state, &attempt)
		require.NoError(t, err)
		if state == "scheduled" {
			assert.Equal(t, 0, attempt)
			cap, err := env.captures.Get(context.Background(), id)
			require.NoError(t, err)
			assert.Equal(t, captures.StatusQueued, cap.Status)
			return
		}
		require.NotEqual(t, "retryable", state)
		require.NotEqual(t, "discarded", state)
		require.NotEqual(t, "completed", state)
		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

type agentEnv struct {
	pool     *pgxpool.Pool
	captures *captures.Service
	plans    *plans.Service
	chat     *inference.FakeChat
}

func startAgent(t *testing.T) *agentEnv {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := captures.New(pool, nil)
	planSvc := plans.New(pool, svc)
	chat := &inference.FakeChat{}
	runner := agent.New(agent.Options{
		Core:  planSvc,
		Model: func() string { return "fake-model" },
	})
	workers := jobs.NewWorkers()
	agent.AddWorker(workers, runner, func() inference.Chat { return chat }, func() string { return "fake-model" })
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		assert.NoError(t, client.Stop(stopCtx))
	})
	return &agentEnv{pool: pool, captures: svc, plans: planSvc, chat: chat}
}

func (e *agentEnv) createCapture(t *testing.T, body string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, _, err := e.captures.Create(context.Background(), captures.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       body,
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)
	return id
}

func (e *agentEnv) waitStatus(t *testing.T, id uuid.UUID, want captures.Status) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		cap, err := e.captures.Get(context.Background(), id)
		require.NoError(t, err)
		if cap.Status == want {
			return
		}
		if cap.Status == captures.StatusFailed && want != captures.StatusFailed {
			t.Fatalf("capture failed: %v", cap.StatusReason)
		}
		if time.Now().After(deadline) {
			t.Fatalf("status = %s, want %s", cap.Status, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *agentEnv) waitJobState(t *testing.T, id uuid.UUID, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var state string
		err := e.pool.QueryRow(context.Background(), `
			SELECT state FROM river.river_job
			WHERE args->>'capture_id' = $1
			ORDER BY id DESC
			LIMIT 1
		`, id.String()).Scan(&state)
		require.NoError(t, err)
		if state == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want %s", state, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
