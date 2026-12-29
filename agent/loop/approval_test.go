package agent_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/jack-barr3tt/donna/agent/loop"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	memserver "github.com/jack-barr3tt/donna/shared/servers/memory"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func TestMemoryCreateRunsUnprompted(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := threads.New(pool, nil)
	planSvc := plans.New(pool, svc)
	clarifySvc := questions.New(pool, svc)
	planSvc.SetQuestions(clarifySvc)

	attSvc, err := attachments.New(pool, svc, attachments.Options{
		Store:    attachments.NewTestStore(t),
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
		Threads:     svc,
		Plans:       planSvc,
		Questions:   clarifySvc,
		Attachments: attSvc,
		Images:      media.NewCache(1024),
		Store:       store.New(pool),
		Reader:      cat.Reader(),
		Chat:        func() inference.Chat { return chat },
		Model:       func() string { return "fake-model" },
		MaxRounds:   10,
	})
	workers := jobs.NewWorkers()
	agent.AddWorker(workers, runner, func() inference.Chat { return chat }, func() string { return "fake-model" })
	plans.AddWorker(workers, planSvc)
	client, err := jobs.New(pool, workers, jobs.Options{FetchPollInterval: 100 * time.Millisecond})
	require.NoError(t, err)
	svc.SetJobs(client)
	planSvc.SetJobs(client)
	planSvc.SetExecutor(cat.Executor())
	require.NoError(t, client.Start(ctx))
	require.NoError(t, jobs.SyncQueue(ctx, client, jobs.QueueAgent, cat.Ready))
	require.NoError(t, jobs.SyncQueue(ctx, client, jobs.QueueExecute, cat.Ready))
	jobs.HoldQueue(ctx, client, jobs.QueueAgent, 50*time.Millisecond, cat.Ready)
	jobs.HoldQueue(ctx, client, jobs.QueueExecute, 50*time.Millisecond, cat.Ready)
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	id := uuid.New()
	_, _, err = svc.Create(ctx, threads.CreateInput{
		ID: id, Source: "text", Body: "Priya is a friend from university",
		CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: "trusted",
	})
	require.NoError(t, err)

	deadline := time.Now().Add(10 * time.Second)

	for {
		cap, err := svc.Get(ctx, id)
		require.NoError(t, err)

		if cap.Status == threads.StatusActioned {
			break
		}

		if cap.Status == threads.StatusFailed {
			t.Fatalf("thread failed: %v", cap.StatusReason)
		}

		if time.Now().After(deadline) {
			t.Fatalf("status = %s, want actioned", cap.Status)
		}

		time.Sleep(50 * time.Millisecond)
	}

	rounds, err := planSvc.RoundsByThread(ctx, id)
	require.NoError(t, err)
	require.NotEmpty(t, rounds)
	require.NotNil(t, rounds[0].Plan)
	require.Len(t, rounds[0].Calls, 1)
	assert.Equal(t, "done", rounds[0].Calls[0].Status)
	require.NotNil(t, rounds[0].Calls[0].DecidedBy)
	assert.Equal(t, "rule", *rounds[0].Calls[0].DecidedBy)

	listed, err := mem.List(ctx, memory.Query{})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "Priya is a friend from university.", listed[0].Content)
}
