package questions_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestTextOnlyAnswersWorkForEveryKind(t *testing.T) {
	env := startClarify(t)
	kinds := []string{"single_choice", "multi_choice", "date", "datetime", "confirm", "free_text"}

	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			id, asked := env.seedTurn(t, kind)
			require.NotEmpty(t, asked)

			env.answer(t, questions.AnswerInput{
				ID:         uuid.New(),
				QuestionID: asked[0].ID,
				Text:       "typed instead",
			})

			got, err := env.svc.ByMessage(context.Background(), asked[0].MessageID)
			require.NoError(t, err)
			require.NotNil(t, got[0].Answer)
			require.NotNil(t, got[0].Answer.Text)
			assert.Equal(t, "typed instead", *got[0].Answer.Text)
			assert.Equal(t, "answered", got[0].Status)

			cap, err := env.threads.Get(context.Background(), id)
			require.NoError(t, err)
			assert.Equal(t, threads.StatusClarifying, cap.Status)
		})
	}
}

func TestEmptyAnswerWithoutSkippedIsRejected(t *testing.T) {
	env := startClarify(t)
	_, asked := env.seedTurn(t, "free_text")

	err := env.svc.Answer(context.Background(), questions.AnswerInput{
		ID:         uuid.New(),
		QuestionID: asked[0].ID,
	})
	require.ErrorIs(t, err, questions.ErrInvalid)
}

func TestConcurrentAnswersFirstReceivedWins(t *testing.T) {
	env := startClarify(t)
	_, asked := env.seedTurn(t, "free_text")
	questionID := asked[0].ID

	var wg sync.WaitGroup

	errs := make([]error, 2)
	texts := []string{"first device", "second device"}

	for i := range texts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			errs[i] = env.svc.Answer(context.Background(), questions.AnswerInput{
				ID:         uuid.New(),
				QuestionID: questionID,
				Text:       texts[i],
				AnsweredAt: time.Now().UTC(),
			})
		}(i)
	}

	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])

	got, err := env.svc.ByMessage(context.Background(), asked[0].MessageID)
	require.NoError(t, err)
	require.NotNil(t, got[0].Answer)
	require.NotNil(t, got[0].Answer.Text)
	assert.Contains(t, texts, *got[0].Answer.Text)

	var n int
	require.NoError(t, env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM question_answers WHERE question_id = $1
	`, questionID).Scan(&n))
	assert.Equal(t, 2, n)
}

func TestSendIsStoredAsMessage(t *testing.T) {
	env := startClarify(t)
	id, asked := env.seedTurn(t, "free_text")
	require.NoError(t, env.plans.Send(context.Background(), id, "look again", nil))

	notes, err := env.svc.ByThread(context.Background(), id)
	require.NoError(t, err)

	var superseded bool

	for _, question := range notes {
		if question.ID == asked[0].ID {
			assert.Equal(t, "superseded", question.Status)

			superseded = true
		}

		assert.NotEqual(t, "Reply", question.Prompt)
	}

	assert.True(t, superseded)

	messages, err := env.threads.ListMessages(context.Background(), id)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(messages), 2)
	assert.Equal(t, "look again", messages[len(messages)-1].Body)

	cap, err := env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, threads.StatusQueued, cap.Status)
}

type clarifyEnv struct {
	pool    *pgxpool.Pool
	threads *threads.Service
	svc     *questions.Service
	plans   *plans.Service
}

func startClarify(t *testing.T) *clarifyEnv {
	t.Helper()
	pool := testdb.Open(t)
	svc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)
	planSvc := plans.New(pool, svc)
	planSvc.SetJobs(client)

	questionsSvc := questions.New(pool, svc)
	planSvc.SetQuestions(questionsSvc)

	return &clarifyEnv{pool: pool, threads: svc, svc: questionsSvc, plans: planSvc}
}

func (e *clarifyEnv) seedTurn(t *testing.T, kind string) (uuid.UUID, []questions.Question) {
	t.Helper()

	ctx := context.Background()
	id := uuid.New()
	_, _, err := e.threads.Create(ctx, threads.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       "need a date",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)
	require.NoError(t, e.threads.Transition(ctx, id, threads.StatusThinking, nil))

	messageID := uuid.New()
	_, err = e.pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, trigger, outcome, created_at, seq)
		VALUES ($1, $2, 'agent', '', 'thread', 'questions', now(), nextval('sync_seq'))
	`, messageID, id)
	require.NoError(t, err)

	question := questions.ProposedQuestion{ID: "q1", Prompt: "When?", Kind: kind}
	if kind == "single_choice" || kind == "multi_choice" {
		question.Options = []questions.Option{
			{ID: "this", Label: "This weekend"},
			{ID: "next", Label: "Next weekend"},
		}
	}

	err = store.New(e.pool).WithTx(ctx, func(st *store.Store) error {
		if err := e.svc.Using(st).StoreQuestions(ctx, messageID, id, []questions.ProposedQuestion{
			question,
			{ID: "q2", Prompt: "Anything to add?", Kind: "free_text"},
		}); err != nil {
			return err
		}

		return e.threads.Using(st).Transition(ctx, id, threads.StatusClarifying, nil)
	})
	require.NoError(t, err)

	questions, err := e.svc.ByMessage(ctx, messageID)
	require.NoError(t, err)

	return id, questions
}

func (e *clarifyEnv) answer(t *testing.T, in questions.AnswerInput) {
	t.Helper()

	if in.AnsweredAt.IsZero() {
		in.AnsweredAt = time.Now().UTC()
	}

	require.NoError(t, e.svc.Answer(context.Background(), in))
}
