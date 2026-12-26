package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestListCloseMemoryIDsMatchesLiveFullText(t *testing.T) {
	pool := testdb.Open(t)
	st := store.New(pool)
	ctx := context.Background()

	priya := uuid.New()
	manchester := uuid.New()
	deleted := uuid.New()
	now := time.Now().UTC()

	require.NoError(t, st.InsertMemory(ctx, store.MemoryInsert{
		ID: priya, Content: "Priya is a friend from university.", Tags: []string{}, ClientTime: now,
	}))
	require.NoError(t, st.InsertMemory(ctx, store.MemoryInsert{
		ID: manchester, Content: "The user lives in Manchester.", Tags: []string{}, ClientTime: now,
	}))
	require.NoError(t, st.InsertMemory(ctx, store.MemoryInsert{
		ID: deleted, Content: "Priya is a friend from university.", Tags: []string{}, ClientTime: now,
	}))
	require.NoError(t, st.DeleteMemory(ctx, deleted, now))

	ids, err := st.ListCloseMemoryIDs(ctx, store.CloseMemoryQuery{
		Content: "Priya is a friend from university.",
		Text:    "Priya is a friend from university.",
		Limit:   15,
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{priya}, ids)

	unrelated, err := st.ListCloseMemoryIDs(ctx, store.CloseMemoryQuery{
		Content: "The user drinks tea every morning.",
		Text:    "The user drinks tea every morning.",
		Limit:   15,
	})
	require.NoError(t, err)
	assert.Empty(t, unrelated)
}
