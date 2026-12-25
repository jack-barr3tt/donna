package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/agent/loop"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestLoadThreadIncludesParentCallsAndResults(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	ctx := context.Background()

	parentID := env.createCapture(t, "add a duck named Ada")
	runID := uuid.New()
	planID := uuid.New()
	callID := uuid.New()
	_, err := env.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, capture_id, round, trigger, steps, outcome, summary)
		VALUES ($1, $2, 1, 'capture', '[]', 'plan', 'Add Ada')
	`, runID, parentID)
	require.NoError(t, err)
	_, err = env.pool.Exec(ctx, `
		INSERT INTO plans (id, run_id, capture_id, summary, status)
		VALUES ($1, $2, $3, 'Add Ada', 'finished')
	`, planID, runID, parentID)
	require.NoError(t, err)
	_, err = env.pool.Exec(ctx, `
		INSERT INTO tool_calls (
			id, plan_id, capture_id, position, server, tool, arguments, summary, status, result
		) VALUES ($1, $2, $3, 0, 'pond', 'ducks_add', '{"name":"Ada"}', 'Add Ada', 'done', 'duck-ada')
	`, callID, planID, parentID)
	require.NoError(t, err)

	childID := uuid.New()
	_, _, err = env.captures.Create(ctx, captures.CreateInput{
		ID:              childID,
		Source:          "followup",
		Body:            "Check whether Ada is in the pond.",
		CapturedAt:      time.Now(),
		CapturedTZ:      "Europe/London",
		Trust:           "trusted",
		ParentCaptureID: &parentID,
	})
	require.NoError(t, err)

	thread, err := env.runner.LoadThread(ctx, childID, "followup", nil)
	require.NoError(t, err)
	require.NotNil(t, thread.Parent)
	require.NotEmpty(t, thread.Parent.Rounds)
	require.NotNil(t, thread.Parent.Rounds[0].Plan)
	require.Len(t, thread.Parent.Rounds[0].Plan.Calls, 1)
	assert.Equal(t, "ducks_add", thread.Parent.Rounds[0].Plan.Calls[0].Tool)
	assert.Equal(t, "duck-ada", thread.Parent.Rounds[0].Plan.Calls[0].Result)
}

func TestLoadThreadIncludesPinnedMemoriesWithinBudget(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.runner = agent.New(agent.Options{
		Captures:          env.captures,
		Plans:             env.plans,
		Clarifications:    env.clarifications,
		Attachments:       env.attachments,
		Store:             store.New(env.pool),
		MaxRounds:         10,
		PinnedTokenBudget: 20,
	})

	mem := memory.New(env.pool, memory.Options{TopK: 15, PinnedTokenBudget: 20})
	ctx := context.Background()

	first, err := mem.Create(ctx, memory.CreateInput{
		Subject: "Home", Content: "Lives in Manchester.", Confirmed: true,
	})
	require.NoError(t, err)
	_, err = mem.Pin(ctx, first.ID, true, time.Now().UTC())
	require.NoError(t, err)

	second, err := mem.Create(ctx, memory.CreateInput{
		Subject: "Tea", Content: "Drinks a large pot of tea every morning before work.", Confirmed: true,
	})
	require.NoError(t, err)
	_, err = mem.Pin(ctx, second.ID, true, time.Now().UTC())
	require.NoError(t, err)

	id := env.createCapture(t, "what is on today")
	thread, err := env.runner.LoadThread(ctx, id, "capture", nil)
	require.NoError(t, err)
	require.Len(t, thread.Pinned, 1)
	assert.Equal(t, first.ID, thread.Pinned[0].ID)
	assert.Equal(t, "Home", thread.Pinned[0].Subject)
}

func TestVisionOffImageCaptureStillHandled(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.vision = false
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Noted the photo from its text.")},
	}

	id := env.createImageCapture(t, "good christmas gift idea for priya", map[string]any{
		"images": []any{map[string]any{
			"taken_at":   "2026-12-20T09:14:00Z",
			"place_name": "John Lewis, Manchester",
			"locality":   "Manchester",
		}},
	})
	env.waitStatus(t, id, captures.StatusNoAction)

	require.NotEmpty(t, env.chat.Requests)
	msg := env.chat.Requests[0].Messages[1]
	assert.Empty(t, imageParts(msg))
	text := messageText(msg)
	assert.Contains(t, text, "The image could not be seen.")
	assert.Contains(t, text, "John Lewis, Manchester")
	assert.Contains(t, text, "Manchester")
	assert.Contains(t, text, "good christmas gift idea for priya")
}

func TestVisionOnSendsImageParts(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.vision = true
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Saw the photo.")},
	}

	id := env.createImageCapture(t, "what is this", nil)
	env.waitStatus(t, id, captures.StatusNoAction)

	require.NotEmpty(t, env.chat.Requests)
	msg := env.chat.Requests[0].Messages[1]
	parts := imageParts(msg)
	require.Len(t, parts, 1)
	assert.True(t, strings.HasPrefix(parts[0], "data:image/jpeg;base64,"))
	assert.Contains(t, messageText(msg), "Shown below.")
}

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

func TestThreeCallPlanRunsNothingUntilDecided(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planThree("Add three ducks")},
		{Raw: doneTurn("Added the ducks.")},
	}
	id := env.createCapture(t, "add three ducks")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)
	assert.Empty(t, env.pond.Ducks())

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds[0].Plan.Calls, 3)
	env.approveAll(t, rounds[0].Plan.Calls[:2])
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, env.pond.Ducks())

	env.approveAll(t, rounds[0].Plan.Calls[2:])
	env.waitRounds(t, id, 2)
	env.waitStatus(t, id, captures.StatusActioned)
	assert.ElementsMatch(t, []string{"Ada", "Bea", "Cyd"}, env.pond.Ducks())
}

func TestTwoStepPlanUsesReturnedID(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: planTurn("Add Bea", testserver.ToolAdd, `{"name":"Bea-after-duck-1"}`, "Add Bea after duck-1")},
		{Raw: doneTurn("Added both ducks.")},
	}
	id := env.createCapture(t, "add Ada then Bea")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	env.approveAll(t, rounds[0].Plan.Calls)

	env.waitRounds(t, id, 2)
	env.waitStatus(t, id, captures.StatusAwaitingApproval)
	rounds, err = env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "plan_finished", rounds[1].Run.Trigger)
	require.NotNil(t, rounds[0].Plan.Calls[0].Result)
	assert.Contains(t, *rounds[0].Plan.Calls[0].Result, "duck-1")
	require.GreaterOrEqual(t, len(env.chat.Requests), 2)
	assert.Contains(t, env.chat.Requests[1].Messages[1].Text, "duck-1")
	assert.Contains(t, string(rounds[1].Plan.Calls[0].Arguments), "duck-1")

	env.approveAll(t, rounds[1].Plan.Calls)
	env.waitStatus(t, id, captures.StatusActioned)
	assert.Equal(t, []string{"Ada", "Bea-after-duck-1"}, env.pond.Ducks())
}

func TestUnknownCallIsRenderedAndMayBeRepeated(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: planTurn("Add Ada again", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: doneTurn("Checked the pond.")},
	}
	id := env.createCapture(t, "add Ada")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)

	callID := rounds[0].Plan.Calls[0].ID
	_, err = env.pool.Exec(context.Background(), `
		UPDATE tool_calls SET status = 'unknown', error = 'outcome unknown after a crash' WHERE id = $1
	`, callID)
	require.NoError(t, err)
	_, err = env.pool.Exec(context.Background(), `UPDATE plans SET status = 'finished' WHERE capture_id = $1`, id)
	require.NoError(t, err)
	require.NoError(t, env.captures.Transition(context.Background(), id, captures.StatusQueued, nil))
	require.NoError(t, env.captures.Requeue(context.Background(), id, ""))

	env.waitRounds(t, id, 2)
	env.waitStatus(t, id, captures.StatusAwaitingApproval)
	rounds, err = env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rounds), 2)
	assert.Contains(t, env.chat.Requests[len(env.chat.Requests)-1].Messages[1].Text, "outcome unknown")
	assert.Equal(t, "proposed", rounds[len(rounds)-1].Plan.Calls[0].Status)
}

func TestTwoRoundQuestionsCarryIntoPrompt(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: questionsTurn("Which weekend?", "single_choice")},
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
	}
	id := env.createCapture(t, "visit next weekend")
	env.waitStatus(t, id, captures.StatusClarifying)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	require.GreaterOrEqual(t, len(rounds[0].Questions), 2)
	assert.Equal(t, "Which weekend?", rounds[0].Questions[0].Prompt)
	assert.Equal(t, "Anything else?", rounds[0].Questions[len(rounds[0].Questions)-1].Prompt)

	env.answerAll(t, rounds[0].Questions, "the later one")
	env.waitRounds(t, id, 2)
	env.waitStatus(t, id, captures.StatusAwaitingApproval)
	require.GreaterOrEqual(t, len(env.chat.Requests), 2)
	prompt := env.chat.Requests[1].Messages[1].Text
	assert.Contains(t, prompt, "Which weekend?")
	assert.Contains(t, prompt, "the later one")
}

func TestQuestionsAndCallsAreRejected(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `{"kind":"questions","calls":[{"server":"pond","tool":"ducks_search","arguments":"{}","summary":null}],"summary":null,"questions":[{"id":"q1","prompt":"Which?","kind":"free_text","options":null}]}`},
		{Raw: doneTurn("Stopped.")},
	}
	id := env.createCapture(t, "mixed turn")
	env.waitStatus(t, id, captures.StatusNoAction)
	require.Len(t, env.chat.Requests, 2)
	assert.Contains(t, env.chat.Requests[1].Messages[len(env.chat.Requests[1].Messages)-1].Text, "questions cannot include calls")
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
	pool           *pgxpool.Pool
	captures       *captures.Service
	plans          *plans.Service
	clarifications *clarifications.Service
	attachments    *attachments.Service
	chat           *inference.FakeChat
	pond           *testserver.Server
	runner         *agent.Runner
	vision         bool
}

func (e *agentEnv) approveAll(t *testing.T, calls []plans.Call) {
	t.Helper()

	for _, call := range calls {
		tx, err := e.pool.Begin(context.Background())
		require.NoError(t, err)
		require.NoError(t, e.plans.ApproveTx(context.Background(), tx, call.ID))
		require.NoError(t, tx.Commit(context.Background()))
	}
}

func startAgent(t *testing.T, limits agent.Limits, maxRounds int) *agentEnv {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := captures.New(pool, nil)
	planSvc := plans.New(pool, svc)
	clarifySvc := clarifications.New(pool, svc)
	planSvc.SetClarifications(clarifySvc)

	attSvc, err := attachments.New(pool, svc, attachments.Options{
		Store:    attachments.NewMemoryStore(),
		MaxBytes: 1 << 20,
	})
	require.NoError(t, err)

	chat := &inference.FakeChat{}
	pond := testserver.New()
	httpSrv := httptest.NewServer(pond.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: ownAllow(testserver.AllowList()),
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	planSvc.SetCatalogue(cat)

	env := &agentEnv{
		pool: pool, captures: svc, plans: planSvc, clarifications: clarifySvc,
		attachments: attSvc, chat: chat, pond: pond,
	}
	runner := agent.New(agent.Options{
		Captures:          svc,
		Plans:             planSvc,
		Clarifications:    clarifySvc,
		Attachments:       attSvc,
		Images:            media.NewCache(1024),
		Vision:            func() bool { return env.vision },
		Store:             store.New(pool),
		Reader:            cat.Reader(),
		Chat:              func() inference.Chat { return chat },
		Model:             func() string { return "fake-model" },
		Limits:            limits,
		MaxRounds:         maxRounds,
		PinnedTokenBudget: 1500,
	})
	workers := jobs.NewWorkers()
	agent.AddWorker(workers, runner, func() inference.Chat { return chat }, func() string { return "fake-model" })
	plans.AddWorker(workers, planSvc)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)
	planSvc.SetJobs(client)
	planSvc.SetExecutor(cat.Executor())
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	env.pond = pond
	env.runner = runner

	return env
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

func planThree(summary string) string {
	return fmt.Sprintf(`{"kind":"plan","summary":%q,"calls":[
		{"server":"pond","tool":"duck_add","arguments":"{\"name\":\"Ada\"}","summary":"Add Ada"},
		{"server":"pond","tool":"duck_add","arguments":"{\"name\":\"Bea\"}","summary":"Add Bea"},
		{"server":"pond","tool":"duck_add","arguments":"{\"name\":\"Cyd\"}","summary":"Add Cyd"}
	]}`, summary)
}

func doneTurn(summary string) string {
	return fmt.Sprintf(`{"kind":"done","calls":null,"summary":%q,"questions":null}`, summary)
}

func questionsTurn(prompt, kind string) string {
	options := "null"
	if kind == "single_choice" || kind == "multi_choice" {
		options = `[{"id":"this","label":"This weekend","url":null},{"id":"next","label":"Next weekend","url":null}]`
	}

	return fmt.Sprintf(`{"kind":"questions","calls":null,"summary":null,"questions":[{"id":"q1","prompt":%q,"kind":%q,"options":%s}]}`, prompt, kind, options)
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

func (e *agentEnv) createImageCapture(t *testing.T, body string, metadata map[string]any) uuid.UUID {
	t.Helper()

	id := uuid.New()
	attID := uuid.New()
	_, _, err := e.captures.Create(context.Background(), captures.CreateInput{
		ID:         id,
		Source:     "photo",
		Body:       body,
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Metadata:   metadata,
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "image", ContentType: "image/png",
		}},
	})
	require.NoError(t, err)

	pngBytes := testPNG(t)
	_, err = e.attachments.Upload(context.Background(), attID, id, "image/png", bytes.NewReader(pngBytes), int64(len(pngBytes)))
	require.NoError(t, err)

	return id
}

func testPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))

	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

func messageText(msg inference.Message) string {
	if len(msg.Parts) == 0 {
		return msg.Text
	}

	var b strings.Builder

	for _, part := range msg.Parts {
		if part.Type != "image_url" {
			b.WriteString(part.Text)
		}
	}

	return b.String()
}

func imageParts(msg inference.Message) []string {
	var out []string

	for _, part := range msg.Parts {
		if part.Type == "image_url" {
			out = append(out, part.ImageURL)
		}
	}

	return out
}

func (e *agentEnv) answerAll(t *testing.T, questions []clarifications.Question, text string) {
	t.Helper()

	for _, question := range questions {
		tx, err := e.pool.Begin(context.Background())
		require.NoError(t, err)
		require.NoError(t, e.clarifications.AnswerTx(context.Background(), tx, clarifications.AnswerInput{
			ID:              uuid.New(),
			ClarificationID: question.ID,
			Text:            text,
			AnsweredAt:      time.Now().UTC(),
		}))
		require.NoError(t, tx.Commit(context.Background()))
	}
}

func (e *agentEnv) waitRounds(t *testing.T, id uuid.UUID, want int) []plans.Round {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		rounds, err := e.plans.RoundsByCapture(context.Background(), id)
		require.NoError(t, err)

		if len(rounds) >= want {
			return rounds
		}

		if time.Now().After(deadline) {
			t.Fatalf("rounds = %d, want %d", len(rounds), want)
		}

		time.Sleep(50 * time.Millisecond)
	}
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
