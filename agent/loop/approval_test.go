package agent_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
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
	memserver "github.com/jack-barr3tt/donna/shared/servers/memory"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestMemoryCreateRunsUnprompted(t *testing.T) {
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

	chat := &inference.FakeChat{Responses: []inference.ChatResponse{
		{Raw: `{"kind":"plan","calls":[{"server":"memory","tool":"memory_create","arguments":"{\"content\":\"Priya is a friend from university.\"}","summary":"Remember Priya"}],"summary":"Remember Priya"}`},
		{Raw: doneTurn("Remembered Priya.")},
	}}

	mem := memory.New(pool, memory.Options{TopK: 15})
	httpSrv := httptest.NewServer(mem.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})

	allow := map[string]tools.Allow{}
	for name, item := range memserver.Allow() {
		allow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  memserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  memserver.ServerNote,
		Tools: allow,
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	planSvc.SetCatalogue(cat)

	runner := agent.New(agent.Options{
		Captures:       svc,
		Plans:          planSvc,
		Clarifications: clarifySvc,
		Attachments:    attSvc,
		Images:         media.NewCache(1024),
		Store:          store.New(pool),
		Reader:         cat.Reader(),
		Chat:           func() inference.Chat { return chat },
		Model:          func() string { return "fake-model" },
		MaxRounds:      10,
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

	id := uuid.New()
	_, _, err = svc.Create(ctx, captures.CreateInput{
		ID: id, Source: "text", Body: "Priya is a friend from university",
		CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: "trusted",
	})
	require.NoError(t, err)

	deadline := time.Now().Add(10 * time.Second)

	for {
		cap, err := svc.Get(ctx, id)
		require.NoError(t, err)

		if cap.Status == captures.StatusActioned {
			break
		}

		if cap.Status == captures.StatusFailed {
			t.Fatalf("capture failed: %v", cap.StatusReason)
		}

		if time.Now().After(deadline) {
			t.Fatalf("status = %s, want actioned", cap.Status)
		}

		time.Sleep(50 * time.Millisecond)
	}

	rounds, err := planSvc.RoundsByCapture(ctx, id)
	require.NoError(t, err)
	require.NotEmpty(t, rounds)
	require.NotNil(t, rounds[0].Plan)
	require.Len(t, rounds[0].Plan.Calls, 1)
	assert.Equal(t, "done", rounds[0].Plan.Calls[0].Status)
	require.NotNil(t, rounds[0].Plan.Calls[0].DecidedBy)
	assert.Equal(t, "rule", *rounds[0].Plan.Calls[0].DecidedBy)

	listed, err := mem.List(ctx, memory.Query{})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "Priya is a friend from university.", listed[0].Content)
}

func TestUndoCreatedTaskNeedsApprovalToDelete(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: doneTurn("Added Ada.")},
		{Raw: planTurn("Look up Ada", testserver.ToolSearch, `{"name":"Ada"}`, "Look up Ada")},
		{Raw: planTurn("Remove Ada", testserver.ToolRemove, `{"name":"Ada"}`, "Remove Ada from the pond")},
	}

	id := uuid.New()
	_, _, err := env.captures.Create(context.Background(), captures.CreateInput{
		ID: id, Source: "text", Body: "add a duck named Ada",
		CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: "trusted",
	})
	require.NoError(t, err)
	env.waitStatus(t, id, captures.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	env.approveAll(t, rounds[0].Plan.Calls)
	env.waitStatus(t, id, captures.StatusActioned)
	assert.Equal(t, []string{"Ada"}, env.pond.Ducks())

	tx, err := env.pool.Begin(context.Background())
	require.NoError(t, err)
	require.NoError(t, env.plans.UndoTx(context.Background(), tx, rounds[0].Plan.Calls[0].ID))
	require.NoError(t, tx.Commit(context.Background()))

	env.waitStatus(t, id, captures.StatusAwaitingApproval)
	rounds, err = env.plans.RoundsByCapture(context.Background(), id)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rounds), 4)

	foundUndo := false

	for _, round := range rounds {
		if round.Run.Trigger == "undo" {
			foundUndo = true
			break
		}
	}

	assert.True(t, foundUndo)

	undo := rounds[len(rounds)-1]
	require.NotNil(t, undo.Plan)
	require.Len(t, undo.Plan.Calls, 1)
	assert.Equal(t, testserver.ToolRemove, undo.Plan.Calls[0].Tool)
	assert.Equal(t, "proposed", undo.Plan.Calls[0].Status)
	assert.Equal(t, []string{"Ada"}, env.pond.Ducks())

	require.NotEmpty(t, env.chat.Requests)

	found := false

	for _, req := range env.chat.Requests {
		if len(req.Messages) > 1 && strings.Contains(req.Messages[1].Text, "Reverse this completed call") {
			found = true
			break
		}
	}

	assert.True(t, found)
}
