package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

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
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
		return id, seq
	}

	id1, seq1 := insert()
	_, seq2 := insert()
	if seq2 <= seq1 {
		t.Fatalf("second insert seq %d, want > %d", seq2, seq1)
	}

	var seq3 int64
	if err := pool.QueryRow(ctx, `
		UPDATE captures SET body = 'buy oat milk and bread', updated_at = now()
		WHERE id = $1
		RETURNING seq
	`, id1).Scan(&seq3); err != nil {
		t.Fatalf("update: %v", err)
	}
	if seq3 <= seq2 {
		t.Fatalf("update seq %d, want > %d", seq3, seq2)
	}
}
