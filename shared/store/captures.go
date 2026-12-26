package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

const captureSelect = `
	SELECT id, source, body, transcript_source, captured_at, captured_tz, metadata,
	       trust, parent_capture_id, status, status_reason, resolved_at, created_at, updated_at
	FROM captures
`

// Capture is a row from the captures table.
type Capture struct {
	ID               uuid.UUID
	Source           string
	Body             string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentCaptureID  *uuid.UUID
	Status           string
	StatusReason     *string
	ResolvedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CaptureInsert is the data needed to insert a capture row.
type CaptureInsert struct {
	ID               uuid.UUID
	Source           string
	Body             string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentCaptureID  *uuid.UUID
	Status           string
}

// AttachmentInsert is a file listed at capture creation.
type AttachmentInsert struct {
	ID          uuid.UUID
	Kind        string
	ContentType string
}

type rowScanner interface {
	Scan(dest ...any) error
}

// GetCapture returns a live capture by ID.
func (s *Store) GetCapture(ctx context.Context, id uuid.UUID) (Capture, error) {
	return scanCapture(s.db.QueryRow(ctx, captureSelect+` WHERE id = $1 AND deleted_at IS NULL`, id))
}

// GetCaptureForUpdate returns a live capture by ID and locks the row.
func (s *Store) GetCaptureForUpdate(ctx context.Context, id uuid.UUID) (Capture, error) {
	return scanCapture(s.db.QueryRow(ctx, captureSelect+` WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
}

// ListCaptures returns captures whose captured_at is in [since, until), oldest first.
func (s *Store) ListCaptures(ctx context.Context, since, until *time.Time) ([]Capture, error) {
	rows, err := s.db.Query(ctx, captureSelect+`
		WHERE deleted_at IS NULL
		  AND ($1::timestamptz IS NULL OR captured_at >= $1)
		  AND ($2::timestamptz IS NULL OR captured_at < $2)
		ORDER BY captured_at ASC, created_at ASC, id ASC
	`, since, until)
	if err != nil {
		return nil, fmt.Errorf("list captures: %w", err)
	}

	return collect(rows, "list captures", scanCapture)
}

// InsertCapture inserts a capture row.
func (s *Store) InsertCapture(ctx context.Context, in CaptureInsert) error {
	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return fmt.Errorf("encode metadata: %w", err)
	}

	_, err = s.db.Exec(ctx, `
		INSERT INTO captures (
			id, source, body, transcript_source, captured_at, captured_tz,
			metadata, trust, parent_capture_id, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, in.ID, in.Source, in.Body, in.TranscriptSource, in.CapturedAt, in.CapturedTZ, meta, in.Trust, in.ParentCaptureID, in.Status)
	if err != nil {
		return fmt.Errorf("insert capture: %w", err)
	}

	return nil
}

// InsertCaptureAttachment inserts an attachment placeholder for a capture.
func (s *Store) InsertCaptureAttachment(ctx context.Context, captureID uuid.UUID, att AttachmentInsert) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO attachments (id, capture_id, kind, content_type)
		VALUES ($1, $2, $3, $4)
	`, att.ID, captureID, att.Kind, att.ContentType)
	if err != nil {
		return fmt.Errorf("insert attachment: %w", err)
	}

	return nil
}

// UpdateCaptureStatus sets status, reason and resolved_at.
func (s *Store) UpdateCaptureStatus(ctx context.Context, id uuid.UUID, status string, reason *string, resolved any) error {
	_, err := s.db.Exec(ctx, `
		UPDATE captures
		SET status = $2, status_reason = $3, resolved_at = $4, updated_at = now()
		WHERE id = $1
	`, id, status, reason, resolved)
	if err != nil {
		return fmt.Errorf("update capture status: %w", err)
	}

	return nil
}

// ClearCaptureResolvedAt clears resolved_at on a queued capture.
func (s *Store) ClearCaptureResolvedAt(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE captures SET resolved_at = NULL, updated_at = now() WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("clear resolved_at: %w", err)
	}

	return nil
}

// UpdateCaptureTranscript stores a transcript body.
func (s *Store) UpdateCaptureTranscript(ctx context.Context, id uuid.UUID, body, transcriptSource string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE captures
		SET body = $2, transcript_source = $3, updated_at = now()
		WHERE id = $1
	`, id, body, transcriptSource)
	if err != nil {
		return fmt.Errorf("store transcript: %w", err)
	}

	return nil
}

// CountPendingCaptureImages counts image attachments that have not been uploaded.
func (s *Store) CountPendingCaptureImages(ctx context.Context, captureID uuid.UUID) (int, error) {
	var pending int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM attachments
		WHERE capture_id = $1 AND kind = 'image' AND uploaded_at IS NULL
	`, captureID).Scan(&pending); err != nil {
		return 0, fmt.Errorf("count pending images: %w", err)
	}

	return pending, nil
}

func scanCapture(row rowScanner) (Capture, error) {
	var (
		cap  Capture
		meta []byte
	)

	err := row.Scan(
		&cap.ID, &cap.Source, &cap.Body, &cap.TranscriptSource, &cap.CapturedAt, &cap.CapturedTZ, &meta,
		&cap.Trust, &cap.ParentCaptureID, &cap.Status, &cap.StatusReason, &cap.ResolvedAt, &cap.CreatedAt, &cap.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Capture{}, ErrNotFound
		}

		return Capture{}, fmt.Errorf("scan capture: %w", err)
	}

	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &cap.Metadata); err != nil {
			return Capture{}, fmt.Errorf("decode metadata: %w", err)
		}
	}

	if cap.Metadata == nil {
		cap.Metadata = map[string]any{}
	}

	return cap, nil
}
