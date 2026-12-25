package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const followupSelect = `
	SELECT id, parent_capture_id, call_id, run_at, instruction, chain_depth, status,
	       capture_id, job_id, created_at, updated_at, seq, deleted_at
	FROM followups
`

// Followup is one scheduled follow-up row.
type Followup struct {
	ID              uuid.UUID
	ParentCaptureID uuid.UUID
	CallID          uuid.UUID
	RunAt           time.Time
	Instruction     string
	ChainDepth      int
	Status          string
	CaptureID       *uuid.UUID
	JobID           *int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Seq             int64
	DeletedAt       *time.Time
}

// FollowupInsert is the data needed to insert a follow-up.
type FollowupInsert struct {
	ID              uuid.UUID
	ParentCaptureID uuid.UUID
	CallID          uuid.UUID
	RunAt           time.Time
	Instruction     string
	ChainDepth      int
}

// GetFollowup returns a live follow-up by ID.
func (s *Store) GetFollowup(ctx context.Context, id uuid.UUID) (Followup, error) {
	return scanFollowup(s.db.QueryRow(ctx, followupSelect+` WHERE id = $1 AND deleted_at IS NULL`, id))
}

// GetFollowupForUpdate returns a live follow-up by ID and locks the row.
func (s *Store) GetFollowupForUpdate(ctx context.Context, id uuid.UUID) (Followup, error) {
	return scanFollowup(s.db.QueryRow(ctx, followupSelect+` WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
}

// GetFollowupByCallID returns the live follow-up created by a tool call.
func (s *Store) GetFollowupByCallID(ctx context.Context, callID uuid.UUID) (Followup, error) {
	return scanFollowup(s.db.QueryRow(ctx, followupSelect+` WHERE call_id = $1 AND deleted_at IS NULL`, callID))
}

// GetFollowupByCaptureID returns the follow-up that created a capture.
func (s *Store) GetFollowupByCaptureID(ctx context.Context, captureID uuid.UUID) (Followup, error) {
	return scanFollowup(s.db.QueryRow(ctx, followupSelect+` WHERE capture_id = $1 AND deleted_at IS NULL`, captureID))
}

// ListFollowups returns live follow-ups, scheduled first by run_at, then the rest newest first.
func (s *Store) ListFollowups(ctx context.Context) ([]Followup, error) {
	rows, err := s.db.Query(ctx, followupSelect+`
		WHERE deleted_at IS NULL
		ORDER BY CASE WHEN status = 'scheduled' THEN 0 ELSE 1 END,
		         CASE WHEN status = 'scheduled' THEN run_at END ASC,
		         run_at DESC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list followups: %w", err)
	}

	return collect(rows, "list followups", scanFollowup)
}

// ListFollowupsByParent returns live follow-ups scheduled from a capture, by run_at.
func (s *Store) ListFollowupsByParent(ctx context.Context, parentID uuid.UUID) ([]Followup, error) {
	rows, err := s.db.Query(ctx, followupSelect+`
		WHERE parent_capture_id = $1 AND deleted_at IS NULL
		ORDER BY run_at ASC, id ASC
	`, parentID)
	if err != nil {
		return nil, fmt.Errorf("list followups by parent: %w", err)
	}

	return collect(rows, "list followups by parent", scanFollowup)
}

// InsertFollowup inserts a scheduled follow-up.
func (s *Store) InsertFollowup(ctx context.Context, in FollowupInsert) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO followups (
			id, parent_capture_id, call_id, run_at, instruction, chain_depth, status
		) VALUES ($1, $2, $3, $4, $5, $6, 'scheduled')
	`, in.ID, in.ParentCaptureID, in.CallID, in.RunAt, in.Instruction, in.ChainDepth)
	if err != nil {
		return fmt.Errorf("insert followup: %w", err)
	}

	return nil
}

// SetFollowupJobID stores the River job that will fire the follow-up.
func (s *Store) SetFollowupJobID(ctx context.Context, id uuid.UUID, jobID int64) error {
	_, err := s.db.Exec(ctx, `
		UPDATE followups SET job_id = $2, updated_at = now() WHERE id = $1
	`, id, jobID)
	if err != nil {
		return fmt.Errorf("set followup job: %w", err)
	}

	return nil
}

// MarkFollowupFired records the capture created when a follow-up fired.
func (s *Store) MarkFollowupFired(ctx context.Context, id, captureID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE followups
		SET status = 'fired', capture_id = $2, updated_at = now()
		WHERE id = $1
	`, id, captureID)
	if err != nil {
		return fmt.Errorf("mark followup fired: %w", err)
	}

	return nil
}

// MarkFollowupCancelled marks a scheduled follow-up cancelled.
func (s *Store) MarkFollowupCancelled(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE followups SET status = 'cancelled', updated_at = now() WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("mark followup cancelled: %w", err)
	}

	return nil
}

// PullFollowups returns follow-up rows with seq > since.
func (s *Store) PullFollowups(ctx context.Context, since int64, limit int) ([]Followup, error) {
	rows, err := s.db.Query(ctx, followupSelect+`
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull followups: %w", err)
	}

	return collect(rows, "pull followups", scanFollowup)
}

func scanFollowup(row rowScanner) (Followup, error) {
	var rec Followup
	if err := row.Scan(
		&rec.ID, &rec.ParentCaptureID, &rec.CallID, &rec.RunAt, &rec.Instruction, &rec.ChainDepth, &rec.Status,
		&rec.CaptureID, &rec.JobID, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Followup{}, ErrNotFound
		}

		return Followup{}, err
	}

	return rec, nil
}
