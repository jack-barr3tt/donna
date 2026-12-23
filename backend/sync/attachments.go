package sync

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AttachmentRecord is attachment metadata as returned by pull.
type AttachmentRecord struct {
	Type        string     `json:"type"`
	ID          uuid.UUID  `json:"id"`
	CaptureID   uuid.UUID  `json:"capture_id"`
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

func pullAttachments(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, capture_id, kind, content_type, bytes, sha256, width, height,
		       uploaded_at, purged_at, seq, deleted_at
		FROM attachments
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull attachments: %w", err)
	}
	defer rows.Close()

	var out []Record

	for rows.Next() {
		var rec AttachmentRecord
		if err := rows.Scan(
			&rec.ID, &rec.CaptureID, &rec.Kind, &rec.ContentType, &rec.Bytes, &rec.SHA256,
			&rec.Width, &rec.Height, &rec.UploadedAt, &rec.PurgedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan attachment: %w", err)
		}

		rec.Type = "attachment"
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull attachments: %w", err)
	}

	return out, nil
}
