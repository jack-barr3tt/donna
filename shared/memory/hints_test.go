package memory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestHintsEmptyQuery(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15})

	got, err := svc.Hints(context.Background(), "  ")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestHintsExtractTagsAndContentWithoutTouch(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15, Search: "fulltext"})
	ctx := context.Background()

	created, err := svc.Create(ctx, memory.CreateInput{
		Content: "My favourite shop is Tesco.",
		Tags:    []string{"shop"},
	})
	require.NoError(t, err)

	got, err := svc.Hints(ctx, "Tesco")
	require.NoError(t, err)
	assert.Equal(t, []string{"shop", "favourite", "tesco"}, got)
	assert.NotContains(t, got, "my")
	assert.NotContains(t, got, "is")

	stored, err := svc.Get(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, stored.UseCount)
	assert.Nil(t, stored.LastUsedAt)
}

func TestHintsCapThemeTerms(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15, Search: "fulltext"})
	ctx := context.Background()

	_, err := svc.Create(ctx, memory.CreateInput{
		Content: "alpha bravo charlie delta echo foxtrot golf hotel india",
		Tags:    []string{"shop", "tesco"},
	})
	require.NoError(t, err)

	got, err := svc.Hints(ctx, "tesco")
	require.NoError(t, err)
	require.Len(t, got, 8)
	assert.Equal(t, []string{"shop", "tesco"}, got[:2])
}

func TestHintsHybridUsesVectorNeighbours(t *testing.T) {
	pool := testdb.Open(t)
	fake := &inference.FakeEmbedding{Dimensions: 768}
	svc := memory.New(pool, memory.Options{TopK: 15, Search: "hybrid"})
	svc.SetEmbedder(func() inference.Embedder { return fake }, func() string { return "fake-embed" })

	ctx := context.Background()

	created, err := svc.Create(ctx, memory.CreateInput{
		Content: "My favourite shop is Tesco.",
		Tags:    []string{"grocery"},
	})
	require.NoError(t, err)

	query := "need to buy milk"
	queryVec, _, err := fake.Embed(ctx, []string{query}, inference.KindQuery)
	require.NoError(t, err)
	setEmbedding(t, pool, created.ID, queryVec[0], "fake-embed")

	got, err := svc.Hints(ctx, query)
	require.NoError(t, err)
	assert.Contains(t, got, "grocery")
	assert.Contains(t, got, "shop")
	assert.Contains(t, got, "tesco")

	full := memory.New(pool, memory.Options{TopK: 15, Search: "fulltext"})
	full.SetEmbedder(func() inference.Embedder { return fake }, func() string { return "fake-embed" })

	words, err := full.Hints(ctx, query)
	require.NoError(t, err)
	assert.Empty(t, words)
}
