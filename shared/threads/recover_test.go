package threads_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestRecoverStuckAgent(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	id := uuid.New()
	_, _, err := svc.Create(ctx, threads.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       "stuck thread",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)
	require.Equal(t, 1, jobCount(t, pool, id))

	_, err = pool.Exec(ctx, `DELETE FROM river.river_job WHERE kind = 'agent' AND args->>'thread_id' = $1`, id.String())
	require.NoError(t, err)
	require.NoError(t, svc.Transition(ctx, id, threads.StatusThinking, nil))

	n, err := svc.RecoverStuckAgent(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, 1, jobCount(t, pool, id))

	n, err = svc.RecoverStuckAgent(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, n)
}
