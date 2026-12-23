package captures_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestTransitions(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	legal := map[captures.Status][]captures.Status{
		captures.StatusReceived:            {captures.StatusAwaitingTranscript, captures.StatusAwaitingAttachments, captures.StatusQueued},
		captures.StatusAwaitingTranscript:  {captures.StatusQueued},
		captures.StatusAwaitingAttachments: {captures.StatusQueued},
		captures.StatusQueued:              {captures.StatusTriaging, captures.StatusPaused},
		captures.StatusTriaging:            {captures.StatusClarifying, captures.StatusAwaitingApproval, captures.StatusExecuting, captures.StatusActioned, captures.StatusNoAction, captures.StatusFailed},
		captures.StatusClarifying:          {captures.StatusQueued},
		captures.StatusAwaitingApproval:    {captures.StatusExecuting, captures.StatusQueued},
		captures.StatusExecuting:           {captures.StatusQueued},
		captures.StatusPaused:              {captures.StatusQueued},
		captures.StatusFailed:              {captures.StatusQueued},
	}

	for _, from := range captures.AllStatuses {
		allowed := map[captures.Status]bool{}
		for _, to := range legal[from] {
			allowed[to] = true
		}

		for _, to := range captures.AllStatuses {
			from, to := from, to
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				id := insertCapture(t, pool, from)

				err := svc.Transition(ctx, id, to, nil)
				if allowed[to] {
					require.NoError(t, err)
					got, err := svc.Get(ctx, id)
					require.NoError(t, err)
					assert.Equal(t, to, got.Status)

					if to.Final() {
						assert.NotNil(t, got.ResolvedAt)
					} else {
						assert.Nil(t, got.ResolvedAt)
					}

					return
				}

				require.ErrorIs(t, err, captures.ErrIllegalTransition)
			})
		}
	}
}

func TestDismissAndRequeue(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	for _, from := range captures.AllStatuses {
		from := from
		t.Run("dismiss_"+string(from), func(t *testing.T) {
			id := insertCapture(t, pool, from)

			err := svc.Dismiss(ctx, id)
			if from.Final() || from == captures.StatusExecuting {
				require.ErrorIs(t, err, captures.ErrIllegalTransition)
				return
			}

			require.NoError(t, err)
			got, err := svc.Get(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, captures.StatusDismissed, got.Status)
			assert.NotNil(t, got.ResolvedAt)
		})

		t.Run("requeue_"+string(from), func(t *testing.T) {
			id := insertCapture(t, pool, from)
			if from.Final() {
				_, err := pool.Exec(ctx, `UPDATE captures SET resolved_at = now() WHERE id = $1`, id)
				require.NoError(t, err)
			}

			require.NoError(t, svc.Requeue(ctx, id, "try again"))
			got, err := svc.Get(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, captures.StatusQueued, got.Status)
			assert.Nil(t, got.ResolvedAt)
			notes, _ := got.Metadata["notes"].([]any)
			require.Len(t, notes, 1)
			assert.Equal(t, "try again", notes[0])
		})
	}
}

func insertCapture(t *testing.T, pool *pgxpool.Pool, status captures.Status) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO captures (
			id, source, body, captured_at, captured_tz, trust, status
		) VALUES ($1, 'text', 'note', $2, 'Europe/London', 'trusted', $3)
	`, id, time.Now(), status)
	require.NoError(t, err)

	return id
}
