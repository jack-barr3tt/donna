package captures_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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
		captures.StatusQueued:              {captures.StatusTriaging},
		captures.StatusTriaging:            {captures.StatusClarifying, captures.StatusAwaitingApproval, captures.StatusActioned, captures.StatusNoAction, captures.StatusFailed},
		captures.StatusClarifying:          {captures.StatusQueued},
		captures.StatusAwaitingApproval:    {captures.StatusActioned, captures.StatusDismissed, captures.StatusQueued},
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
					if err != nil {
						t.Fatalf("legal transition failed: %v", err)
					}
					got, err := svc.Get(ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					if got.Status != to {
						t.Fatalf("status = %s, want %s", got.Status, to)
					}
					if to.Final() && got.ResolvedAt == nil {
						t.Fatal("resolved_at not set on final state")
					}
					if !to.Final() && got.ResolvedAt != nil {
						t.Fatal("resolved_at set on non-final state")
					}
					return
				}
				if !errors.Is(err, captures.ErrIllegalTransition) {
					t.Fatalf("illegal transition error = %v", err)
				}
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
			if from.Final() {
				if !errors.Is(err, captures.ErrIllegalTransition) {
					t.Fatalf("dismiss final error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := svc.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != captures.StatusDismissed {
				t.Fatalf("status = %s", got.Status)
			}
			if got.ResolvedAt == nil {
				t.Fatal("resolved_at not set")
			}
		})

		t.Run("requeue_"+string(from), func(t *testing.T) {
			id := insertCapture(t, pool, from)
			if from.Final() {
				if _, err := pool.Exec(ctx, `UPDATE captures SET resolved_at = now() WHERE id = $1`, id); err != nil {
					t.Fatal(err)
				}
			}
			if err := svc.Requeue(ctx, id, "try again"); err != nil {
				t.Fatal(err)
			}
			got, err := svc.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != captures.StatusQueued {
				t.Fatalf("status = %s, want queued", got.Status)
			}
			if got.ResolvedAt != nil {
				t.Fatal("resolved_at not cleared on requeue")
			}
			notes, _ := got.Metadata["notes"].([]any)
			if len(notes) != 1 || notes[0] != "try again" {
				t.Fatalf("notes = %#v", got.Metadata["notes"])
			}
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
	if err != nil {
		t.Fatalf("insert capture: %v", err)
	}
	return id
}
