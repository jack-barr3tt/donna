package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestCaptureSeqIncreasesOnInsertAndUpdate(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()

	insert := func() (uuid.UUID, int64) {
		t.Helper()

		id := uuid.New()

		var seq int64

		err := pool.QueryRow(ctx, `
			INSERT INTO captures (
				id, source, body, captured_at, captured_tz, trust, status
			) VALUES ($1, 'text', 'buy oat milk', $2, 'Europe/London', 'trusted', 'received')
			RETURNING seq
		`, id, time.Now()).Scan(&seq)
		require.NoError(t, err)

		return id, seq
	}

	id1, seq1 := insert()
	_, seq2 := insert()
	assert.Greater(t, seq2, seq1)

	var seq3 int64
	require.NoError(t, pool.QueryRow(ctx, `
		UPDATE captures SET body = 'buy oat milk and bread', updated_at = now()
		WHERE id = $1
		RETURNING seq
	`, id1).Scan(&seq3))
	assert.Greater(t, seq3, seq2)
}
