package memory_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestHybridSearchMissingEmbeddingsAndFulltextMode(t *testing.T) {
	pool := testdb.Open(t)
	fake := &inference.FakeEmbedding{Dimensions: 768}
	svc := memory.New(pool, memory.Options{TopK: 15, Search: "hybrid"})
	svc.SetEmbedder(func() inference.Embedder { return fake }, func() string { return "fake-embed" })

	ctx := context.Background()

	plain, err := svc.Create(ctx, memory.CreateInput{
		Content: "The dentist appointment moved to Thursday.",
	})
	require.NoError(t, err)

	found, err := svc.Search(ctx, memory.Query{Text: "dentist"})
	require.NoError(t, err)
	require.NotEmpty(t, found)
	assert.Equal(t, plain.ID, found[0].ID)

	gp, err := svc.Create(ctx, memory.CreateInput{
		Content: "The user is registered with the local GP practice.",
	})
	require.NoError(t, err)

	queryVec, _, err := fake.Embed(ctx, []string{"Book a doctor's appointment"}, inference.KindQuery)
	require.NoError(t, err)
	setEmbedding(t, pool, gp.ID, queryVec[0], "fake-embed")

	tea, err := svc.Create(ctx, memory.CreateInput{
		Content: "The user drinks a large pot of tea every morning.",
	})
	require.NoError(t, err)

	teaVec, _, err := fake.Embed(ctx, []string{tea.Content}, inference.KindDocument)
	require.NoError(t, err)
	setEmbedding(t, pool, tea.ID, teaVec[0], "fake-embed")

	hybrid, err := svc.Search(ctx, memory.Query{Text: "Book a doctor's appointment"})
	require.NoError(t, err)
	require.NotEmpty(t, hybrid)
	assert.Equal(t, gp.ID, hybrid[0].ID)
	assert.Greater(t, hybrid[0].Score, 0.9)

	for _, hit := range hybrid {
		assert.NotEqual(t, tea.ID, hit.ID)
	}

	full := memory.New(pool, memory.Options{TopK: 15, Search: "fulltext"})
	full.SetEmbedder(func() inference.Embedder { return fake }, func() string { return "fake-embed" })

	words, err := full.Search(ctx, memory.Query{Text: "Book a doctor's appointment"})
	require.NoError(t, err)

	for _, hit := range words {
		assert.NotEqual(t, gp.ID, hit.ID)
	}
}

func TestReembedWritesEveryMemory(t *testing.T) {
	pool := testdb.Open(t)
	fake := &inference.FakeEmbedding{Dimensions: 768}
	model := "model-a"
	svc := memory.New(pool, memory.Options{TopK: 15})
	svc.SetEmbedder(func() inference.Embedder { return fake }, func() string { return model })

	ctx := context.Background()

	first, err := svc.Create(ctx, memory.CreateInput{Content: "Priya is a friend from university."})
	require.NoError(t, err)
	second, err := svc.Create(ctx, memory.CreateInput{Content: "Priya lives in York."})
	require.NoError(t, err)

	require.NoError(t, svc.Reembed(ctx))
	assert.Equal(t, "model-a", embeddingModel(t, pool, first.ID))
	assert.Equal(t, "model-a", embeddingModel(t, pool, second.ID))

	model = "model-b"

	require.NoError(t, svc.OnEmbeddingSettingsChanged(ctx))
	assert.Equal(t, "model-b", embeddingModel(t, pool, first.ID))
	assert.Equal(t, "model-b", embeddingModel(t, pool, second.ID))
}

func TestCreateEnqueuesEmbedJob(t *testing.T) {
	pool := testdb.Open(t)
	fake := &inference.FakeEmbedding{Dimensions: 768}
	svc := memory.New(pool, memory.Options{TopK: 15})
	svc.SetEmbedder(func() inference.Embedder { return fake }, func() string { return "fake-embed" })

	workers := jobs.NewWorkers()
	memory.AddWorker(workers, svc)
	client, err := jobs.New(pool, workers, jobs.Options{FetchPollInterval: 100 * time.Millisecond})
	require.NoError(t, err)
	svc.SetJobs(client)

	ctx := context.Background()
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	created, err := svc.Create(ctx, memory.CreateInput{Content: "The user lives in Manchester."})
	require.NoError(t, err)

	deadline := time.Now().Add(10 * time.Second)

	for {
		if embeddingModel(t, pool, created.ID) == "fake-embed" {
			return
		}

		if time.Now().After(deadline) {
			t.Fatal("memory was not embedded")
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func TestEmbedWorkerSnoozesWhenUnavailable(t *testing.T) {
	pool := testdb.Open(t)
	fake := &inference.FakeEmbedding{
		Dimensions: 768,
		ProbeErr:   inference.ErrUnavailable,
	}
	svc := memory.New(pool, memory.Options{TopK: 15})
	svc.SetEmbedder(func() inference.Embedder { return fake }, func() string { return "fake-embed" })

	workers := jobs.NewWorkers()
	memory.AddWorker(workers, svc)
	client, err := jobs.New(pool, workers, jobs.Options{FetchPollInterval: 100 * time.Millisecond})
	require.NoError(t, err)
	svc.SetJobs(client)

	ctx := context.Background()
	created, err := svc.Create(ctx, memory.CreateInput{Content: "The user lives in Manchester."})
	require.NoError(t, err)

	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, client.Stop(stopCtx))
	})

	deadline := time.Now().Add(10 * time.Second)

	for {
		var (
			state   string
			attempt int
		)

		err := pool.QueryRow(ctx, `
			SELECT state, attempt FROM river.river_job
			WHERE kind = 'memory_embed' AND args->>'memory_id' = $1
		`, created.ID.String()).Scan(&state, &attempt)
		require.NoError(t, err)

		if state == "scheduled" {
			assert.Equal(t, 0, attempt)
			assert.Empty(t, embeddingModel(t, pool, created.ID))

			return
		}

		require.NotEqual(t, "retryable", state)
		require.NotEqual(t, "discarded", state)

		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func TestDoctorAppointmentFindsGP(t *testing.T) {
	base := os.Getenv("DONNA_TEST_EMBEDDING_URL")
	if base == "" {
		t.Skip("DONNA_TEST_EMBEDDING_URL not set")
	}

	model := os.Getenv("DONNA_TEST_EMBEDDING_MODEL")
	if model == "" {
		model = "text-embedding-3-small"
	}

	key := os.Getenv("DONNA_TEST_EMBEDDING_KEY")
	if key == "" {
		key = os.Getenv("OPENAI_API_KEY")
	}

	client, err := inference.NewEmbedding(inference.EmbedConfig{
		BaseURL:    base,
		Model:      model,
		Dimensions: 768,
	}, key)
	require.NoError(t, err)

	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15, Search: "hybrid"})
	svc.SetEmbedder(func() inference.Embedder { return client }, func() string { return model })

	ctx := context.Background()

	gp, err := svc.Create(ctx, memory.CreateInput{
		Content: "The user's GP is at the local surgery.",
	})
	require.NoError(t, err)
	_, err = svc.Create(ctx, memory.CreateInput{
		Content: "The user drinks a large pot of tea every morning.",
	})
	require.NoError(t, err)

	require.NoError(t, svc.Reembed(ctx))

	found, err := svc.Search(ctx, memory.Query{Text: "Book a doctor's appointment"})
	require.NoError(t, err)
	require.NotEmpty(t, found)
	assert.Equal(t, gp.ID, found[0].ID)
	assert.Greater(t, found[0].Score, 0.3)
}

func setEmbedding(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, vec []float32, model string) {
	t.Helper()

	_, err := pool.Exec(context.Background(), `
		UPDATE memories SET embedding = $2::vector, embedding_model = $3 WHERE id = $1
	`, id, store.EncodeVector(vec), model)
	require.NoError(t, err)
}

func embeddingModel(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) string {
	t.Helper()

	var model *string

	err := pool.QueryRow(context.Background(), `SELECT embedding_model FROM memories WHERE id = $1`, id).Scan(&model)
	require.NoError(t, err)

	if model == nil {
		return ""
	}

	return *model
}
