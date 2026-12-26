package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestSearchIDsFullTextOnly(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	alpha := insertDoc(t, pool, "alpha uniquealpha", unit(0), true)
	insertDoc(t, pool, "bravo uniquebravo", unit(1), true)

	ids, err := store.New(pool).SearchIDs(ctx, store.SearchQuery{
		Table: docsTable(),
		Text:  "uniquealpha",
		Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{alpha}, ids)
}

func TestSearchIDsRankFusionOrder(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	// FTS: A then B. Vector: B, C, A. RRF with k=60 ranks B, A, C.
	a := insertDoc(t, pool, "alpha uniquealpha uniquebravo", unit(1), true)
	b := insertDoc(t, pool, "bravo uniquebravo", unit(0), true)
	c := insertDoc(t, pool, "charlie uniquecharlie", mix(0.7, 0.7), true)

	ids, err := store.New(pool).SearchIDs(ctx, store.SearchQuery{
		Table:  docsTable(),
		Text:   "uniquealpha OR uniquebravo",
		Vector: unit(0),
		Model:  "test-model",
		Limit:  10,
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{b, a, c}, ids)
}

func TestSearchIDsMissingEmbeddingStillMatchesFullText(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	plain := insertDoc(t, pool, "dentist appointment Thursday", nil, false)
	insertDoc(t, pool, "unrelated grocery list", unit(0), true)

	ids, err := store.New(pool).SearchIDs(ctx, store.SearchQuery{
		Table:  docsTable(),
		Text:   "dentist",
		Vector: unit(0),
		Model:  "test-model",
		Limit:  10,
	})
	require.NoError(t, err)
	assert.Contains(t, ids, plain)
}

func TestSearchHitsDropsWeakVectorNeighbours(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	strong := insertDoc(t, pool, "semantic match", unit(0), true)
	weak := insertDoc(t, pool, "unrelated leftover", unit(1), true)
	keyword := insertDoc(t, pool, "dentist appointment Thursday", unit(1), true)

	hits, err := store.New(pool).SearchHits(ctx, store.SearchQuery{
		Table:     docsTable(),
		Text:      "dentist",
		Vector:    unit(0),
		Model:     "test-model",
		MinCosine: 0.3,
		Limit:     10,
	})
	require.NoError(t, err)

	ids := make([]uuid.UUID, len(hits))
	byID := map[uuid.UUID]store.SearchHit{}

	for i, hit := range hits {
		ids[i] = hit.ID
		byID[hit.ID] = hit
	}

	assert.Contains(t, ids, strong)
	assert.Contains(t, ids, keyword)
	assert.NotContains(t, ids, weak)
	assert.InDelta(t, 1.0, byID[strong].Score, 0.001)
	assert.InDelta(t, 0.0, byID[keyword].Score, 0.001)
}

func TestSearchIDsIgnoresOtherEmbeddingModel(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	setupDocs(t, pool)

	stale := insertDoc(t, pool, "semantic neighbour", unit(0), true)
	_, err := pool.Exec(ctx, `UPDATE docs SET embedding_model = 'old-model' WHERE id = $1`, stale)
	require.NoError(t, err)

	ids, err := store.New(pool).SearchIDs(ctx, store.SearchQuery{
		Table:  docsTable(),
		Text:   "no-such-token",
		Vector: unit(0),
		Model:  "test-model",
		Limit:  10,
	})
	require.NoError(t, err)
	assert.Empty(t, ids)
}

func docsTable() store.SearchTable {
	return store.SearchTable{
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
		embedding = store.EncodeVector(pad(vec))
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
