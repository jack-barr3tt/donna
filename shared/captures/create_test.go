package captures_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestCreateRoutingAndIdempotency(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	t.Run("text enqueues the agent", func(t *testing.T) {
		id := uuid.New()
		cap, created, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "text",
			Body:       "buy oat milk",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		require.NoError(t, err)
		assert.True(t, created)
		assert.Equal(t, captures.StatusQueued, cap.Status)
		assert.Equal(t, 1, jobCount(t, pool, id))

		again, created, err := svc.Create(ctx, captures.CreateInput{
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

		var capturesN int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, id).Scan(&capturesN))
		assert.Equal(t, 1, capturesN)
	})

	t.Run("voice empty body waits for transcript", func(t *testing.T) {
		id := uuid.New()
		cap, _, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "voice",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
		})
		require.NoError(t, err)
		assert.Equal(t, captures.StatusAwaitingTranscript, cap.Status)
		assert.Equal(t, 0, jobCount(t, pool, id))
	})

	t.Run("image attachments wait for upload", func(t *testing.T) {
		id := uuid.New()
		cap, _, err := svc.Create(ctx, captures.CreateInput{
			ID:         id,
			Source:     "photo",
			CapturedAt: time.Now(),
			CapturedTZ: "Europe/London",
			Attachments: []captures.Attachment{{
				ID:          uuid.New(),
				Kind:        "image",
				ContentType: "image/jpeg",
			}},
		})
		require.NoError(t, err)
		assert.Equal(t, captures.StatusAwaitingAttachments, cap.Status)
		assert.Equal(t, 0, jobCount(t, pool, id))
	})
}

func startService(t *testing.T, pool *pgxpool.Pool) (*captures.Service, *jobs.Client) {
	t.Helper()

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)

	return svc, client
}

func jobCount(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()

	var n int
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job WHERE args->>'capture_id' = $1
	`, id.String()).Scan(&n))

	return n
}
