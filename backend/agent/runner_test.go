package agent_test

import (
	"context"
	"encoding/json"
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
	"github.com/jack-barr3tt/donna/backend/tools"
	"github.com/jack-barr3tt/donna/backend/tools/testserver"
)

func TestCallsThenPlan(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: callsTurn(testserver.ToolSearch, `{"name":"Ada"}`)},
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
	}
	id := env.createCapture(t, "add a duck named Ada")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.Equal(t, "plan", rounds[0].Run.Outcome)
	require.NotNil(t, rounds[0].Plan)
	require.Len(t, rounds[0].Plan.Calls, 1)
	assert.Equal(t, testserver.ToolAdd, rounds[0].Plan.Calls[0].Tool)
	assert.Equal(t, "proposed", rounds[0].Plan.Calls[0].Status)
	assert.Contains(t, string(rounds[0].Run.Steps), "found Ada")
	assert.Empty(t, env.pond.Ducks())
}

func TestCallsThenDone(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: callsTurn(testserver.ToolSearch, `{"name":"Ada"}`)},
		{Raw: doneTurn("Looked up Ada.")},
	}
	id := env.createCapture(t, "find Ada")
	env.waitStatus(t, id, captures.StatusNoAction)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.Equal(t, "done", rounds[0].Run.Outcome)
	assert.Equal(t, "Looked up Ada.", rounds[0].Run.Summary)
	assert.Contains(t, string(rounds[0].Run.Steps), testserver.ToolSearch)
}

func TestSeveralPureTurnsThenDone(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: callsTurn(testserver.ToolSearch, `{"name":"Ada"}`)},
		{Raw: callsTurn(testserver.ToolSearch, `{"name":"Bea"}`)},
		{Raw: doneTurn("Looked up both ducks.")},
	}
	id := env.createCapture(t, "find Ada and Bea")
	env.waitStatus(t, id, captures.StatusNoAction)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)

	var steps []map[string]any
	require.NoError(t, json.Unmarshal(rounds[0].Run.Steps, &steps))
	assert.Len(t, steps, 2)
}

func TestInvalidTurnsAreRepairedOnce(t *testing.T) {
	cases := []struct {
		name string
		bad  string
		good string
		want captures.Status
	}{
		{
			name: "plan with pure tool",
			bad:  planTurn("Search", testserver.ToolSearch, `{"name":"Ada"}`, "Look up Ada"),
			good: doneTurn("Looked instead."),
			want: captures.StatusNoAction,
		},
		{
			name: "calls with impure tool",
			bad:  callsTurn(testserver.ToolAdd, `{"name":"Ada"}`),
			good: doneTurn("Did not add."),
			want: captures.StatusNoAction,
		},
		{
			name: "mixed kinds",
			bad:  `{"kind":"done","calls":[{"server":"pond","tool":"ducks_search","arguments":"{}","summary":null}],"summary":"Nope"}`,
			good: doneTurn("Finished."),
			want: captures.StatusNoAction,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := startAgent(t, agent.Limits{}, 10)
			env.chat.Responses = []inference.ChatResponse{{Raw: tc.bad}, {Raw: tc.good}}
			id := env.createCapture(t, "check validation")
			env.waitStatus(t, id, tc.want)
			require.Len(t, env.chat.Requests, 2)
			assert.Contains(t, env.chat.Requests[1].Messages[len(env.chat.Requests[1].Messages)-1].Text, "Validation errors")
		})
	}
}

func TestSecondInvalidTurnFailsCapture(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `{"kind":"plan"}`},
		{Raw: `{"kind":"plan"}`},
	}
	id := env.createCapture(t, "bad output")
	env.waitStatus(t, id, captures.StatusFailed)
	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.Equal(t, "invalid", rounds[0].Run.Outcome)
}

func TestFailingPureCallContinues(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: callsTurn(testserver.ToolCount, `{}`)},
		{Raw: doneTurn("The pond is empty.")},
	}
	id := env.createCapture(t, "how many ducks")
	env.waitStatus(t, id, captures.StatusNoAction)
	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	assert.Contains(t, string(rounds[0].Run.Steps), "the pond has no ducks")
}

func TestPureLimitOmitsCalls(t *testing.T) {
	env := startAgent(t, agent.Limits{MaxPureTurns: 1, MaxPureCallsPerTurn: 10, MaxCallsPerPlan: 10, ContextMaxTokens: 24000}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: callsTurn(testserver.ToolSearch, `{"name":"Ada"}`)},
		{Raw: doneTurn("Stopped looking.")},
	}
	id := env.createCapture(t, "find Ada")
	env.waitStatus(t, id, captures.StatusNoAction)
	require.GreaterOrEqual(t, len(env.chat.Requests), 2)
	assert.NotContains(t, schemaKinds(t, env.chat.Requests[1].JSONSchema), "calls")
}

func TestContextLimitOmitsCalls(t *testing.T) {
	env := startAgent(t, agent.Limits{MaxPureTurns: 20, MaxPureCallsPerTurn: 10, MaxCallsPerPlan: 10, ContextMaxTokens: 1}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Too much context to look anything up.")},
	}
	id := env.createCapture(t, "find Ada")
	env.waitStatus(t, id, captures.StatusNoAction)
	require.NotEmpty(t, env.chat.Requests)
	assert.NotContains(t, schemaKinds(t, env.chat.Requests[0].JSONSchema), "calls")
}

func TestPauseAtRoundLimitAndContinue(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 1)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `not json`},
		{Raw: `still not json`},
		{Raw: doneTurn("Continued after pause.")},
	}
	id := env.createCapture(t, "pause me")
	env.waitStatus(t, id, captures.StatusFailed)
	_, err := env.captures.Retry(context.Background(), id)
	require.NoError(t, err)
	env.waitStatus(t, id, captures.StatusPaused)

	require.NoError(t, env.captures.Requeue(context.Background(), id, "keep going"))
	env.waitStatus(t, id, captures.StatusNoAction)
	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "requeue", rounds[1].Run.Trigger)
}

func TestUntrustedResultTaintsCapture(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: callsTurn(testserver.ToolSighting, `{"name":"Ada"}`)},
		{Raw: doneTurn("Heard a sighting.")},
	}
	id := env.createCapture(t, "any duck sightings?")
	env.waitStatus(t, id, captures.StatusNoAction)
	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.True(t, rounds[0].Run.Tainted)

	tainted, err := env.plans.EffectiveTaint(context.Background(), id)
	require.NoError(t, err)
	assert.True(t, tainted)
}

func TestRequeueRunsAnotherRound(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Nothing to do.")},
		{Raw: doneTurn("Still nothing to do.")},
	}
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
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.ProbeErr = fmt.Errorf("%w: down", inference.ErrUnavailable)

	id := env.createCapture(t, "call the dentist")
	deadline := time.Now().Add(10 * time.Second)

	for {
		var (
			state   string
			attempt int
		)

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
	pond     *testserver.Server
}

func startAgent(t *testing.T, limits agent.Limits, maxRounds int) *agentEnv {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := captures.New(pool, nil)
	planSvc := plans.New(pool, svc, maxRounds)
	chat := &inference.FakeChat{}
	pond := testserver.New()
	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
	require.NoError(t, cat.RegisterOwn(tools.OwnServer{
		Name:  testserver.ServerName,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: ownAllow(testserver.AllowList()),
		MCP:   pond.MCP(),
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	runner := agent.New(agent.Options{
		Core:   planSvc,
		Reader: cat.Reader(),
		Chat:   func() inference.Chat { return chat },
		Model:  func() string { return "fake-model" },
		Limits: limits,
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

	return &agentEnv{pool: pool, captures: svc, plans: planSvc, chat: chat, pond: pond}
}

func ownAllow(in map[string]testserver.Allow) map[string]tools.Allow {
	out := make(map[string]tools.Allow, len(in))
	for name, allow := range in {
		out[name] = tools.Allow{Access: allow.Access, Approval: allow.Approval}
	}

	return out
}

func callsTurn(tool, args string) string {
	return fmt.Sprintf(`{"kind":"calls","calls":[{"server":"pond","tool":%q,"arguments":%q,"summary":null}],"summary":null}`, tool, args)
}

func planTurn(summary, tool, args, callSummary string) string {
	return fmt.Sprintf(`{"kind":"plan","calls":[{"server":"pond","tool":%q,"arguments":%q,"summary":%q}],"summary":%q}`, tool, args, callSummary, summary)
}

func doneTurn(summary string) string {
	return fmt.Sprintf(`{"kind":"done","calls":null,"summary":%q}`, summary)
}

func schemaKinds(t *testing.T, schema map[string]any) []string {
	t.Helper()

	props, _ := schema["properties"].(map[string]any)
	kind, _ := props["kind"].(map[string]any)
	raw, _ := kind["enum"].([]any)

	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}

	return out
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
