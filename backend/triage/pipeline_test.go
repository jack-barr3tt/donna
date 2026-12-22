package triage_test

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

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/integrations"
	"github.com/jack-barr3tt/donna/backend/integrations/testint"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
	"github.com/jack-barr3tt/donna/backend/triage"
)

func TestValidPlanCreatesProposedActions(t *testing.T) {
	env := startTriage(t, toyRegistry(t))
	env.chat.Responses = []inference.ChatResponse{{Raw: validDuckPlan("pip")}}

	id := env.createCapture(t, "add a duck named pip")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	actions, err := env.pipeline.Store().ActionsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, actions, 1)
	assert.Equal(t, testint.ActionName, actions[0].Type)
	assert.Equal(t, "proposed", actions[0].Status)
	assert.Equal(t, "manual", actions[0].ApprovalMode)
	assert.Equal(t, "pip", actions[0].Display.Title)
	assert.JSONEq(t, `{"name":"pip"}`, string(actions[0].Params))

	runs, err := env.pipeline.Store().RunsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.Equal(t, "awaiting_approval", runs[0].Outcome)
	assert.Equal(t, "triage", runs[0].PromptName)
	assert.NotEmpty(t, runs[0].PromptVersion)
	assert.Equal(t, "fake-model", runs[0].Model)
	assert.Contains(t, runs[0].RawOutput, "duck.add")
}

func TestInvalidPlanRepairsOnce(t *testing.T) {
	env := startTriage(t, toyRegistry(t))
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `{"summary":"x","interpretation":"x","confidence":0.5,"actions":[{"id":"a1","type":"duck.add","confidence":0.5,"rationale":"add","params":{}}],"clarifications":[]}`},
		{Raw: validDuckPlan("pip")},
	}

	id := env.createCapture(t, "add a duck named pip")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	require.Len(t, env.chat.Requests, 2)
	assert.Contains(t, env.chat.Requests[1].Messages[len(env.chat.Requests[1].Messages)-1].Text, "Validation errors")

	actions, err := env.pipeline.Store().ActionsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, actions, 1)
}

func TestTwoInvalidPlansFailCapture(t *testing.T) {
	env := startTriage(t, toyRegistry(t))
	bad := `{"summary":"x","interpretation":"x","confidence":0.5,"actions":[{"id":"a1","type":"duck.add","confidence":0.5,"rationale":"add","params":{}}],"clarifications":[]}`
	env.chat.Responses = []inference.ChatResponse{{Raw: bad}, {Raw: bad}}

	id := env.createCapture(t, "add a duck")
	env.waitStatus(t, id, captures.StatusFailed)

	cap, err := env.captures.Get(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, cap.StatusReason)
	assert.Contains(t, *cap.StatusReason, "params")

	runs, err := env.pipeline.Store().RunsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.Equal(t, "invalid", runs[0].Outcome)
	assert.NotEmpty(t, runs[0].ValidationErrors)
	require.Len(t, env.chat.Requests, 2)
}

func TestForwardReferencesAndCyclesRejected(t *testing.T) {
	reg := toyRegistry(t)
	schema, err := triage.PlanSchema(reg, defaultLimits())
	require.NoError(t, err)
	vc := integrations.ValidationContext{CaptureID: uuid.NewString(), Timezone: "Europe/London"}

	forward, err := triage.DecodePlan(`{
		"summary":"x","interpretation":"x","confidence":0.5,
		"actions":[
			{"id":"a1","type":"duck.add","confidence":0.5,"rationale":"first","params":{"name":"@a2"}},
			{"id":"a2","type":"duck.add","confidence":0.5,"rationale":"second","params":{"name":"pip"}}
		],
		"clarifications":[]
	}`)
	require.NoError(t, err)
	_, errs := triage.ValidatePlan(context.Background(), forward, schema, reg, defaultLimits(), vc)
	require.NotEmpty(t, errs)
	assert.Contains(t, join(errs), "not an earlier action")

	cycle, err := triage.DecodePlan(`{
		"summary":"x","interpretation":"x","confidence":0.5,
		"actions":[
			{"id":"a1","type":"duck.add","confidence":0.5,"rationale":"first","params":{"name":"@a2"}},
			{"id":"a2","type":"duck.add","confidence":0.5,"rationale":"second","params":{"name":"@a1"}}
		],
		"clarifications":[]
	}`)
	require.NoError(t, err)
	_, errs = triage.ValidatePlan(context.Background(), cycle, schema, reg, defaultLimits(), vc)
	require.NotEmpty(t, errs)
	assert.Contains(t, join(errs), "not an earlier action")
}

func TestValidReferencesProduceDependsOn(t *testing.T) {
	env := startTriage(t, toyRegistry(t))
	env.chat.Responses = []inference.ChatResponse{{Raw: `{
		"summary":"two ducks","interpretation":"add two ducks","confidence":0.8,
		"actions":[
			{"id":"a1","type":"duck.add","confidence":0.9,"rationale":"first","params":{"name":"pip"}},
			{"id":"a2","type":"duck.add","confidence":0.8,"rationale":"second","params":{"name":"@a1"}}
		],
		"clarifications":[]
	}`}}

	id := env.createCapture(t, "add pip then another duck")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	actions, err := env.pipeline.Store().ActionsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, actions, 2)
	var first, second triage.Action
	for _, action := range actions {
		var params struct {
			Name string `json:"name"`
		}
		require.NoError(t, json.Unmarshal(action.Params, &params))
		switch params.Name {
		case "pip":
			first = action
		case "@a1":
			second = action
		}
	}
	require.NotEqual(t, uuid.Nil, first.ID)
	require.NotEqual(t, uuid.Nil, second.ID)
	assert.Empty(t, first.DependsOn)
	require.Len(t, second.DependsOn, 1)
	assert.Equal(t, first.ID, second.DependsOn[0])
}

func TestTriageSnoozesWhenChatUnavailable(t *testing.T) {
	env := startTriage(t, toyRegistry(t))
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

func TestPlanSchemaContainsOnlyEnabledActionTypes(t *testing.T) {
	reg := integrations.NewRegistry()
	require.NoError(t, integrations.RegisterCore(reg))
	schema, err := triage.PlanSchema(reg, defaultLimits())
	require.NoError(t, err)
	raw, err := json.Marshal(schema)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"none"`)
	assert.NotContains(t, string(raw), `"duck.add"`)

	env := startTriage(t, toyRegistry(t))
	env.chat.Responses = []inference.ChatResponse{{Raw: validDuckPlan("pip")}}
	id := env.createCapture(t, "add a duck named pip")
	env.waitStatus(t, id, captures.StatusAwaitingApproval)
	require.NotEmpty(t, env.chat.Requests)
	sent, err := json.Marshal(env.chat.Requests[0].JSONSchema)
	require.NoError(t, err)
	assert.Contains(t, string(sent), `"duck.add"`)
	assert.Contains(t, string(sent), `"none"`)
	assert.NotContains(t, string(sent), `"task.create"`)
}

type triageEnv struct {
	pool     *pgxpool.Pool
	captures *captures.Service
	pipeline *triage.Pipeline
	chat     *inference.FakeChat
}

func startTriage(t *testing.T, reg *integrations.Registry) *triageEnv {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := captures.New(pool, nil)
	chat := &inference.FakeChat{}
	pipeline := triage.New(triage.Options{
		Pool:     pool,
		Captures: svc,
		Registry: reg,
		Limits:   defaultLimits(),
		Chat:     func() inference.Chat { return chat },
		Model:    func() string { return "fake-model" },
	})
	workers := jobs.NewWorkers()
	triage.AddWorker(workers, pipeline, svc, func() inference.Chat { return chat }, func() string { return "fake-model" })
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		assert.NoError(t, client.Stop(stopCtx))
	})
	return &triageEnv{pool: pool, captures: svc, pipeline: pipeline, chat: chat}
}

func (e *triageEnv) createCapture(t *testing.T, body string) uuid.UUID {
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

func (e *triageEnv) waitStatus(t *testing.T, id uuid.UUID, want captures.Status) {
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

func toyRegistry(t *testing.T) *integrations.Registry {
	t.Helper()
	reg := integrations.NewRegistry()
	require.NoError(t, integrations.RegisterCore(reg))
	require.NoError(t, reg.Register(testint.Named("testint")))
	return reg
}

func defaultLimits() config.Triage {
	return config.Triage{
		MaxActionsPerPlan:    10,
		MaxQuestionsPerRound: 4,
		MaxRounds:            5,
		MaxLookupPasses:      2,
		MaxLookupsPerPass:    5,
		ImageMaxEdgePx:       1024,
	}
}

func validDuckPlan(name string) string {
	return fmt.Sprintf(`{"summary":"add a duck","interpretation":"the user wants a duck","confidence":0.9,"actions":[{"id":"a1","type":"duck.add","confidence":0.9,"rationale":"add the duck","params":{"name":%q}}],"clarifications":[]}`, name)
}

func join(errs []string) string {
	out := ""
	for i, err := range errs {
		if i > 0 {
			out += "; "
		}
		out += err
	}
	return out
}
