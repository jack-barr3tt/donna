package sync

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
)

// MessageRecord is a message row as returned by pull.
type MessageRecord struct {
	Type      string     `json:"type"`
	ID        uuid.UUID  `json:"id"`
	ThreadID  uuid.UUID  `json:"thread_id"`
	Role      string     `json:"role"`
	Body      string     `json:"body"`
	Trigger   *string    `json:"trigger"`
	Outcome   *string    `json:"outcome"`
	Tainted   bool       `json:"tainted"`
	CreatedAt time.Time  `json:"created_at"`
	Seq       int64      `json:"seq"`
	DeletedAt *time.Time `json:"deleted_at"`
}

// RegisterMessages adds the messages pull source.
func RegisterMessages(r *Registry) {
	r.RegisterPull(pullMessages)
}

func pullMessages(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullMessages(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := MessageRecord{
			Type: "message", ID: row.ID, ThreadID: row.ThreadID, Role: row.Role, Body: row.Body,
			Tainted: row.Tainted, CreatedAt: row.CreatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		if row.Trigger != "" {
			trigger := row.Trigger
			rec.Trigger = &trigger
		}

		if row.Outcome != "" {
			outcome := row.Outcome
			rec.Outcome = &outcome
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}
