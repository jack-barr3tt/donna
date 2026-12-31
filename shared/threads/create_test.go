package threads_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestCreateRoutingAndIdempotency(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	t.Run("text enqueues the agent", func(t *testing.T) {
		id := uuid.New()
		cap, created, err := svc.Create(ctx, threads.CreateInput{
			ID:         id,
			Source:     "text",
			Body:       "buy oat milk",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		require.NoError(t, err)
		assert.True(t, created)
		assert.Equal(t, threads.StatusQueued, cap.Status)
		assert.Equal(t, 1, jobCount(t, pool, id))

		again, created, err := svc.Create(ctx, threads.CreateInput{
			ID:         id,
			Source:     "text",
			Body:       "buy oat milk",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		require.NoError(t, err)
		assert.False(t, created)
		assert.Equal(t, id, again.ID)
		assert.Equal(t, 1, jobCount(t, pool, id))

		var threadsN int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM threads WHERE id = $1`, id).Scan(&threadsN))
		assert.Equal(t, 1, threadsN)
	})

	t.Run("voice empty body waits for transcript", func(t *testing.T) {
		id := uuid.New()
		cap, _, err := svc.Create(ctx, threads.CreateInput{
			ID:         id,
			Source:     "voice",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		require.NoError(t, err)
		assert.Equal(t, threads.StatusAwaitingTranscript, cap.Status)
		assert.Equal(t, 0, jobCount(t, pool, id))
	})

	t.Run("image attachments wait for upload", func(t *testing.T) {
		id := uuid.New()
		cap, _, err := svc.Create(ctx, threads.CreateInput{
			ID:         id,
			Source:     "photo",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
			Attachments: []threads.Attachment{{
				ID:          uuid.New(),
				Kind:        "image",
				ContentType: "image/jpeg",
			}},
		})
		require.NoError(t, err)
		assert.Equal(t, threads.StatusAwaitingAttachments, cap.Status)
		assert.Equal(t, 0, jobCount(t, pool, id))
	})
}

func startService(t *testing.T, pool *pgxpool.Pool) (*threads.Service, *jobs.Client) {
	t.Helper()

	svc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)

	return svc, client
}

func jobCount(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()

	var n int
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job WHERE kind = 'agent' AND args->>'thread_id' = $1
	`, id.String()).Scan(&n))

	return n
}
