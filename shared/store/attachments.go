package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Attachment is a stored attachment row, including storage path.
type Attachment struct {
	ID          uuid.UUID
	CaptureID   uuid.UUID
	Kind        string
	ContentType string
	Bytes       *int64
	SHA256      *string
	Width       *int
	Height      *int
	StoragePath *string
	UploadedAt  *time.Time
	PurgedAt    *time.Time
}

// ExpiredAttachment is an attachment past retention.
type ExpiredAttachment struct {
	ID   uuid.UUID
	Path *string
}

const attachmentSelect = `
	SELECT id, capture_id, kind, content_type, bytes, sha256, width, height,
	       storage_path, uploaded_at, purged_at
	FROM attachments
`

// GetAttachment returns a live attachment by ID.
func (s *Store) GetAttachment(ctx context.Context, id uuid.UUID) (Attachment, error) {
	return scanAttachment(s.db.QueryRow(ctx, attachmentSelect+` WHERE id = $1 AND deleted_at IS NULL`, id))
}

// GetAttachmentForUpdate returns a live attachment by ID and locks the row.
func (s *Store) GetAttachmentForUpdate(ctx context.Context, id uuid.UUID) (Attachment, error) {
	return scanAttachment(s.db.QueryRow(ctx, attachmentSelect+` WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
}

// ListImageAttachments returns a capture's image attachments in insertion order.
func (s *Store) ListImageAttachments(ctx context.Context, captureID uuid.UUID) ([]Attachment, error) {
	return s.listAttachments(ctx, attachmentSelect+`
		WHERE deleted_at IS NULL AND capture_id = $1 AND kind = 'image'
		ORDER BY seq
	`, captureID)
}

// ListAttachmentsByCaptureIDs returns attachment metadata for the given captures.
func (s *Store) ListAttachmentsByCaptureIDs(ctx context.Context, ids []uuid.UUID) ([]Attachment, error) {
	if len(ids) == 0 {
		return []Attachment{}, nil
	}

	return s.listAttachments(ctx, attachmentSelect+`
		WHERE deleted_at IS NULL AND capture_id = ANY($1)
		ORDER BY capture_id, id
	`, ids)
}

// RecordAttachmentUpload stores upload metadata.
func (s *Store) RecordAttachmentUpload(ctx context.Context, id uuid.UUID, n int64, sum string, width, height *int, key string, now time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE attachments
		SET bytes = $2, sha256 = $3, width = $4, height = $5,
		    storage_path = $6, uploaded_at = $7
		WHERE id = $1
	`, id, n, sum, width, height, key, now)
	if err != nil {
		return fmt.Errorf("record upload: %w", err)
	}

	return nil
}

// ListExpiredAttachments lists uploaded attachments of kind whose capture resolved at or before cutoff.
func (s *Store) ListExpiredAttachments(ctx context.Context, kind string, cutoff time.Time) ([]ExpiredAttachment, error) {
	rows, err := s.db.Query(ctx, `
		SELECT a.id, a.storage_path
		FROM attachments a
		JOIN captures c ON c.id = a.capture_id
		WHERE a.kind = $1
		  AND a.purged_at IS NULL
		  AND a.uploaded_at IS NOT NULL
		  AND c.resolved_at IS NOT NULL
		  AND c.resolved_at <= $2
		  AND c.deleted_at IS NULL
	`, kind, cutoff)
	if err != nil {
		return nil, fmt.Errorf("list expired %s: %w", kind, err)
	}
	defer rows.Close()

	var items []ExpiredAttachment

	for rows.Next() {
		var it ExpiredAttachment
		if err := rows.Scan(&it.ID, &it.Path); err != nil {
			return nil, fmt.Errorf("scan expired attachment: %w", err)
		}

		items = append(items, it)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list expired %s: %w", kind, err)
	}

	return items, nil
}

// MarkAttachmentPurged sets purged_at.
func (s *Store) MarkAttachmentPurged(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE attachments SET purged_at = $2 WHERE id = $1 AND purged_at IS NULL
	`, id, now)
	if err != nil {
		return fmt.Errorf("mark purged: %w", err)
	}

	return nil
}

func (s *Store) listAttachments(ctx context.Context, sql string, args ...any) ([]Attachment, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()

	var out []Attachment

	for rows.Next() {
		att, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, att)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}

	if out == nil {
		out = []Attachment{}
	}

	return out, nil
}

func scanAttachment(row rowScanner) (Attachment, error) {
	var att Attachment

	err := row.Scan(
		&att.ID, &att.CaptureID, &att.Kind, &att.ContentType, &att.Bytes, &att.SHA256,
		&att.Width, &att.Height, &att.StoragePath, &att.UploadedAt, &att.PurgedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Attachment{}, ErrNotFound
		}

		return Attachment{}, fmt.Errorf("scan attachment: %w", err)
	}

	return att, nil
}
