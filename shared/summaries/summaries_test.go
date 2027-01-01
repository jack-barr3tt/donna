package summaries_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/summaries"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestInitialSummary(t *testing.T) {
	env := startSummaries(t)
	id := env.create(t, "buy oat milk")

	env.chat.Responses = []inference.ChatResponse{{Raw: `{"summary":"Buy oat milk"}`}}
	require.NoError(t, env.svc.Summarize(context.Background(), id, "initial"))

	cap, err := env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, cap.Summary)
	assert.Equal(t, "Buy oat milk", *cap.Summary)
	require.NotNil(t, cap.SummaryStage)
	assert.Equal(t, "initial", *cap.SummaryStage)

	require.NoError(t, env.svc.Summarize(context.Background(), id, "initial"))
	assert.Len(t, env.chat.Requests, 1)
}

func TestRefineWaitsForIdleAndReview(t *testing.T) {
	env := startSummaries(t)
	id := env.create(t, "book the dentist")

	cap, err := env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Greater(t, env.svc.RefineDelay(cap), time.Duration(0))

	require.NoError(t, env.threads.Transition(context.Background(), id, threads.StatusThinking, nil))
	require.NoError(t, env.threads.Transition(context.Background(), id, threads.StatusClarifying, nil))
	cap, err = env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, env.idle, env.svc.RefineDelay(cap))

	require.NoError(t, env.threads.Transition(context.Background(), id, threads.StatusQueued, nil))
	require.NoError(t, env.threads.Transition(context.Background(), id, threads.StatusThinking, nil))
	require.NoError(t, env.threads.Transition(context.Background(), id, threads.StatusNoAction, nil))

	_, err = env.pool.Exec(context.Background(), `UPDATE threads SET updated_at = now() - interval '2 hours' WHERE id = $1`, id)
	require.NoError(t, err)

	cap, err = env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, time.Duration(0), env.svc.RefineDelay(cap))

	env.chat.Responses = []inference.ChatResponse{{Raw: `{"summary":"Dentist booking"}`}}
	require.NoError(t, env.svc.Summarize(context.Background(), id, "refined"))

	cap, err = env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, cap.Summary)
	assert.Equal(t, "Dentist booking", *cap.Summary)
	require.NotNil(t, cap.SummaryStage)
	assert.Equal(t, "refined", *cap.SummaryStage)
}

func TestCreateEnqueuesInitialSummary(t *testing.T) {
	env := startSummaries(t)
	id := env.create(t, "call mum")

	var n int
	require.NoError(t, env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job
		WHERE kind = 'summarize_thread' AND args->>'thread_id' = $1 AND args->>'stage' = 'initial'
	`, id.String()).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestExistingThreadWithoutSummaryIsLeftAlone(t *testing.T) {
	env := startSummaries(t)
	id := uuid.New()
	_, err := env.pool.Exec(context.Background(), `
		INSERT INTO threads (id, source, captured_at, captured_tz, trust, status)
		VALUES ($1, 'text', now(), 'Europe/London', 'untrusted', 'no_action')
	`, id)
	require.NoError(t, err)
	_, err = env.pool.Exec(context.Background(), `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'user', 'buy oat milk', now(), nextval('sync_seq'))
	`, uuid.New(), id)
	require.NoError(t, err)

	var n int
	require.NoError(t, env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job
		WHERE kind = 'summarize_thread' AND args->>'thread_id' = $1
	`, id.String()).Scan(&n))
	assert.Equal(t, 0, n)

	cap, err := env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Nil(t, cap.Summary)
	assert.Nil(t, cap.SummaryStage)
}

func TestDisabledSummariesSkipJobsAndWrites(t *testing.T) {
	env := startSummaries(t)
	env.threads.SetSummaries(false)
	env.svc.SetEnabled(false)
	id := env.create(t, "call mum")

	var n int
	require.NoError(t, env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job
		WHERE kind = 'summarize_thread' AND args->>'thread_id' = $1
	`, id.String()).Scan(&n))
	assert.Equal(t, 0, n)

	env.chat.Responses = []inference.ChatResponse{{Raw: `{"summary":"Call mum"}`}}
	require.NoError(t, env.svc.Summarize(context.Background(), id, "initial"))
	assert.Empty(t, env.chat.Requests)

	cap, err := env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Nil(t, cap.Summary)
}

type summaryEnv struct {
	pool    *pgxpool.Pool
	threads *threads.Service
	svc     *summaries.Service
	chat    *inference.FakeChat
	idle    time.Duration
}

func startSummaries(t *testing.T) *summaryEnv {
	t.Helper()

	pool := testdb.Open(t)
	threadSvc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	threadSvc.SetJobs(client)
	threadSvc.SetSummaryIdle(time.Hour)

	planSvc := plans.New(pool, threadSvc)
	questionSvc := questions.New(pool, threadSvc)
	planSvc.SetQuestions(questionSvc)

	chat := &inference.FakeChat{}
	svc := summaries.New(pool, threadSvc, planSvc, questionSvc, func() inference.Chat { return chat }, time.Hour)
	svc.SetJobs(client)

	return &summaryEnv{pool: pool, threads: threadSvc, svc: svc, chat: chat, idle: time.Hour}
}

func (e *summaryEnv) create(t *testing.T, body string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, _, err := e.threads.Create(context.Background(), threads.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       body,
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)

	return id
}
