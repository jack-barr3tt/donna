package search_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/search"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestFindFullTextOnly(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	alpha := insertDoc(t, pool, "alpha uniquealpha", unit(0), true)
	insertDoc(t, pool, "bravo uniquebravo", unit(1), true)

	ids, err := search.Find(ctx, store.New(pool), search.Query{
		Table: docsTable(),
		Text:  "uniquealpha",
		Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{alpha}, ids)
}

func TestFindRankFusionOrder(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	// FTS: A then B. Vector: B, C, A. RRF with k=60 ranks B, A, C.
	a := insertDoc(t, pool, "alpha uniquealpha uniquebravo", unit(1), true)
	b := insertDoc(t, pool, "bravo uniquebravo", unit(0), true)
	c := insertDoc(t, pool, "charlie uniquecharlie", mix(0.7, 0.7), true)

	ids, err := search.Find(ctx, store.New(pool), search.Query{
		Table:  docsTable(),
		Text:   "uniquealpha OR uniquebravo",
		Vector: unit(0),
		Model:  "test-model",
		Limit:  10,
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{b, a, c}, ids)
}

func TestFindMissingEmbeddingStillMatchesFullText(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	plain := insertDoc(t, pool, "dentist appointment Thursday", nil, false)
	insertDoc(t, pool, "unrelated grocery list", unit(0), true)

	ids, err := search.Find(ctx, store.New(pool), search.Query{
		Table:  docsTable(),
		Text:   "dentist",
		Vector: unit(0),
		Model:  "test-model",
		Limit:  10,
	})
	require.NoError(t, err)
	require.NotEmpty(t, ids)
	assert.Equal(t, plain, ids[0])
}

func TestFindIgnoresOtherEmbeddingModel(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	stale := insertDoc(t, pool, "semantic neighbour", unit(0), true)
	_, err := pool.Exec(ctx, `UPDATE docs SET embedding_model = 'old-model' WHERE id = $1`, stale)
	require.NoError(t, err)

	ids, err := search.Find(ctx, store.New(pool), search.Query{
		Table:  docsTable(),
		Text:   "no-such-token",
		Vector: unit(0),
		Model:  "test-model",
		Limit:  10,
	})
	require.NoError(t, err)
	assert.Empty(t, ids)
}

func docsTable() search.Table {
	return search.Table{
		Name:         "docs",
		IDColumn:     "id",
		TextColumn:   "search",
		VectorColumn: "embedding",
		ModelColumn:  "embedding_model",
	}
}

func setupDocs(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	_, err := pool.Exec(context.Background(), `
		CREATE TABLE docs (
			id uuid PRIMARY KEY,
			body text NOT NULL,
			search tsvector NOT NULL,
			embedding vector(768),
			embedding_model text
		)
	`)
	require.NoError(t, err)
}

func insertDoc(t *testing.T, pool *pgxpool.Pool, body string, vec []float32, embedded bool) uuid.UUID {
	t.Helper()

	id := uuid.New()

	var (
		embedding any
		model     any
	)

	if embedded {
		embedding = search.EncodeVector(pad(vec))
		model = "test-model"
	}

	_, err := pool.Exec(context.Background(), `
		INSERT INTO docs (id, body, search, embedding, embedding_model)
		VALUES ($1, $2, to_tsvector('english', $2), $3::vector, $4)
	`, id, body, embedding, model)
	require.NoError(t, err)

	return id
}

func unit(i int) []float32 {
	v := make([]float32, 768)
	v[i] = 1

	return v
}

func mix(a, b float32) []float32 {
	v := make([]float32, 768)
	v[0] = a
	v[1] = b

	return v
}

func pad(v []float32) []float32 {
	if len(v) == 768 {
		return v
	}

	out := make([]float32, 768)
	copy(out, v)

	return out
}
