package clarifications_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/agentcontract"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/clarifications"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

func TestTextOnlyAnswersWorkForEveryKind(t *testing.T) {
	env := startClarify(t)
	kinds := []string{"single_choice", "multi_choice", "date", "datetime", "confirm", "free_text"}

	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			id, questions := env.seedRound(t, kind)
			require.NotEmpty(t, questions)

			env.answer(t, clarifications.AnswerInput{
				ID:              uuid.New(),
				ClarificationID: questions[0].ID,
				Text:            "typed instead",
			})

			got, err := env.svc.ByRun(context.Background(), *questions[0].RunID)
			require.NoError(t, err)
			require.NotNil(t, got[0].Answer)
			require.NotNil(t, got[0].Answer.Text)
			assert.Equal(t, "typed instead", *got[0].Answer.Text)
			assert.Equal(t, "answered", got[0].Status)

			cap, err := env.captures.Get(context.Background(), id)
			require.NoError(t, err)
			assert.Equal(t, captures.StatusClarifying, cap.Status)
		})
	}
}

func TestEmptyAnswerWithoutSkippedIsRejected(t *testing.T) {
	env := startClarify(t)
	_, questions := env.seedRound(t, "free_text")

	tx, err := env.pool.Begin(context.Background())
	require.NoError(t, err)
	err = env.svc.AnswerTx(context.Background(), tx, clarifications.AnswerInput{
		ID:              uuid.New(),
		ClarificationID: questions[0].ID,
	})
	require.ErrorIs(t, err, clarifications.ErrInvalid)
	require.NoError(t, tx.Rollback(context.Background()))
}

func TestConcurrentAnswersFirstReceivedWins(t *testing.T) {
	env := startClarify(t)
	_, questions := env.seedRound(t, "free_text")
	questionID := questions[0].ID

	var wg sync.WaitGroup

	errs := make([]error, 2)
	texts := []string{"first device", "second device"}

	for i := range texts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			tx, err := env.pool.Begin(context.Background())
			if err != nil {
				errs[i] = err
				return
			}
			defer func() { _ = tx.Rollback(context.Background()) }()

			if err := env.svc.AnswerTx(context.Background(), tx, clarifications.AnswerInput{
				ID:              uuid.New(),
				ClarificationID: questionID,
				Text:            texts[i],
				AnsweredAt:      time.Now().UTC(),
			}); err != nil {
				errs[i] = err
				return
			}

			errs[i] = tx.Commit(context.Background())
		}(i)
	}

	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])

	got, err := env.svc.ByRun(context.Background(), *questions[0].RunID)
	require.NoError(t, err)
	require.NotNil(t, got[0].Answer)
	require.NotNil(t, got[0].Answer.Text)
	assert.Contains(t, texts, *got[0].Answer.Text)

	var n int
	require.NoError(t, env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM clarification_answers WHERE clarification_id = $1
	`, questionID).Scan(&n))
	assert.Equal(t, 2, n)
}

func TestRequeueNoteIsStoredAsSyntheticAnswer(t *testing.T) {
	env := startClarify(t)
	id, _ := env.seedRound(t, "free_text")
	require.NoError(t, env.captures.Transition(context.Background(), id, captures.StatusQueued, nil))
	require.NoError(t, env.svc.Requeue(context.Background(), id, "look again"))

	notes, err := env.svc.ByCapture(context.Background(), id)
	require.NoError(t, err)

	var found bool

	for _, question := range notes {
		if question.Prompt == "Requeue note" && question.Answer != nil && question.Answer.Text != nil && *question.Answer.Text == "look again" {
			found = true
		}
	}

	assert.True(t, found)

	cap, err := env.captures.Get(context.Background(), id)
	require.NoError(t, err)

	_, hasNotes := cap.Metadata["notes"]
	assert.False(t, hasNotes)
}

type clarifyEnv struct {
	pool     *pgxpool.Pool
	captures *captures.Service
	svc      *clarifications.Service
}

func startClarify(t *testing.T) *clarifyEnv {
	t.Helper()
	pool := testdb.Open(t)
	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)

	return &clarifyEnv{pool: pool, captures: svc, svc: clarifications.New(pool, svc)}
}

func (e *clarifyEnv) seedRound(t *testing.T, kind string) (uuid.UUID, []clarifications.Question) {
	t.Helper()

	ctx := context.Background()
	id := uuid.New()
	_, _, err := e.captures.Create(ctx, captures.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       "need a date",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)
	require.NoError(t, e.captures.Transition(ctx, id, captures.StatusTriaging, nil))

	runID := uuid.New()
	_, err = e.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, capture_id, round, trigger, outcome)
		VALUES ($1, $2, 1, 'capture', 'questions')
	`, runID, id)
	require.NoError(t, err)

	question := agentcontract.ProposedQuestion{ID: "q1", Prompt: "When?", Kind: kind}
	if kind == "single_choice" || kind == "multi_choice" {
		question.Options = []agentcontract.QuestionOption{
			{ID: "this", Label: "This weekend"},
			{ID: "next", Label: "Next weekend"},
		}
	}

	tx, err := e.pool.Begin(ctx)
	require.NoError(t, err)
	require.NoError(t, e.svc.StoreQuestionsTx(ctx, tx, runID, id, []agentcontract.ProposedQuestion{question}))
	require.NoError(t, e.captures.TransitionTx(ctx, tx, id, captures.StatusClarifying, nil))
	require.NoError(t, tx.Commit(ctx))

	questions, err := e.svc.ByRun(ctx, runID)
	require.NoError(t, err)

	return id, questions
}

func (e *clarifyEnv) answer(t *testing.T, in clarifications.AnswerInput) {
	t.Helper()

	if in.AnsweredAt.IsZero() {
		in.AnsweredAt = time.Now().UTC()
	}

	tx, err := e.pool.Begin(context.Background())
	require.NoError(t, err)
	require.NoError(t, e.svc.AnswerTx(context.Background(), tx, in))
	require.NoError(t, tx.Commit(context.Background()))
}
