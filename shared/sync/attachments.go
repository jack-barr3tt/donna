package sync

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
)

// AttachmentRecord is attachment metadata as returned by pull.
type AttachmentRecord struct {
	Type        string     `json:"type"`
	ID          uuid.UUID  `json:"id"`
	ThreadID    uuid.UUID  `json:"thread_id"`
	MessageID   uuid.UUID  `json:"message_id"`
	Kind        string     `json:"kind"`
	ContentType string     `json:"content_type"`
	Bytes       *int64     `json:"bytes"`
	SHA256      *string    `json:"sha256"`
	Width       *int       `json:"width"`
	Height      *int       `json:"height"`
	UploadedAt  *time.Time `json:"uploaded_at"`
	PurgedAt    *time.Time `json:"purged_at"`
	Seq         int64      `json:"seq"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// RegisterAttachments adds the attachments pull source.
func RegisterAttachments(r *Registry) {
	r.RegisterPull(pullAttachments)
}

func pullAttachments(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullAttachments(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := AttachmentRecord{
			Type: "attachment", ID: row.ID, ThreadID: row.ThreadID, MessageID: row.MessageID, Kind: row.Kind,
			ContentType: row.ContentType, Bytes: row.Bytes, SHA256: row.SHA256,
			Width: row.Width, Height: row.Height, UploadedAt: row.UploadedAt, PurgedAt: row.PurgedAt,
			Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}
