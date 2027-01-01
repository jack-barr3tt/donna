package threads_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestTransitions(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	legal := map[threads.Status][]threads.Status{
		threads.StatusReceived:            {threads.StatusAwaitingTranscript, threads.StatusAwaitingAttachments, threads.StatusQueued},
		threads.StatusAwaitingTranscript:  {threads.StatusQueued},
		threads.StatusAwaitingAttachments: {threads.StatusQueued},
		threads.StatusQueued:              {threads.StatusThinking, threads.StatusPaused},
		threads.StatusThinking:            {threads.StatusClarifying, threads.StatusAwaitingApproval, threads.StatusExecuting, threads.StatusActioned, threads.StatusNoAction, threads.StatusFailed},
		threads.StatusClarifying:          {threads.StatusQueued},
		threads.StatusAwaitingApproval:    {threads.StatusExecuting, threads.StatusQueued},
		threads.StatusExecuting:           {threads.StatusQueued},
		threads.StatusPaused:              {threads.StatusQueued},
		threads.StatusFailed:              {threads.StatusQueued},
	}

	for _, from := range threads.AllStatuses {
		allowed := map[threads.Status]bool{}
		for _, to := range legal[from] {
			allowed[to] = true
		}

		for _, to := range threads.AllStatuses {
			from, to := from, to
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				id := insertThread(t, pool, from)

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

				require.ErrorIs(t, err, threads.ErrIllegalTransition)
			})
		}
	}
}

func TestDismissAndSend(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	for _, from := range threads.AllStatuses {
		from := from
		t.Run("dismiss_"+string(from), func(t *testing.T) {
			id := insertThread(t, pool, from)

			err := svc.Dismiss(ctx, id)
			if from.Final() || from == threads.StatusExecuting {
				require.ErrorIs(t, err, threads.ErrIllegalTransition)
				return
			}

			require.NoError(t, err)
			got, err := svc.Get(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, threads.StatusDismissed, got.Status)
			assert.NotNil(t, got.ResolvedAt)
		})

		t.Run("send_"+string(from), func(t *testing.T) {
			id := insertThread(t, pool, from)
			if from.Final() {
				_, err := pool.Exec(ctx, `UPDATE threads SET resolved_at = now() WHERE id = $1`, id)
				require.NoError(t, err)
			}

			err := svc.Send(ctx, id, "try again", nil)
			if from == threads.StatusQueued || from == threads.StatusThinking || from == threads.StatusExecuting {
				require.ErrorIs(t, err, threads.ErrIllegalTransition)

				got, getErr := svc.Get(ctx, id)
				require.NoError(t, getErr)
				assert.Equal(t, from, got.Status)

				return
			}

			require.NoError(t, err)
			got, err := svc.Get(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, threads.StatusQueued, got.Status)
			assert.Nil(t, got.ResolvedAt)
		})
	}
}

func TestSendWithImageWaitsForUpload(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	svc, _ := startService(t, pool)

	id := insertThread(t, pool, threads.StatusClarifying)
	attID := uuid.New()
	err := svc.Send(ctx, id, "see this", []threads.Attachment{{
		ID:          attID,
		Kind:        "image",
		ContentType: "image/jpeg",
	}})
	require.NoError(t, err)

	got, err := svc.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, threads.StatusAwaitingAttachments, got.Status)

	var messageID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT message_id FROM attachments WHERE id = $1 AND thread_id = $2
	`, attID, id).Scan(&messageID))
	assert.NotEqual(t, uuid.Nil, messageID)
}

func insertThread(t *testing.T, pool *pgxpool.Pool, status threads.Status) uuid.UUID {
	t.Helper()

	id := uuid.New()
	now := time.Now()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO threads (
			id, source, captured_at, captured_tz, trust, status
		) VALUES ($1, 'text', $2, 'Europe/London', 'trusted', $3)
	`, id, now, status)
	require.NoError(t, err)

	_, err = pool.Exec(context.Background(), `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'user', 'note', $3, nextval('sync_seq'))
	`, uuid.New(), id, now)
	require.NoError(t, err)

	return id
}
