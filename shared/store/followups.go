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
	SELECT id, parent_thread_id, call_id, run_at, instruction, chain_depth, status,
	       thread_id, job_id, created_at, updated_at, seq, deleted_at
	FROM followups
`

// Followup is one scheduled follow-up row.
type Followup struct {
	ID             uuid.UUID
	ParentThreadID uuid.UUID
	CallID         uuid.UUID
	RunAt          time.Time
	Instruction    string
	ChainDepth     int
	Status         string
	ThreadID       *uuid.UUID
	JobID          *int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Seq            int64
	DeletedAt      *time.Time
}

// FollowupInsert is the data needed to insert a follow-up.
type FollowupInsert struct {
	ID             uuid.UUID
	ParentThreadID uuid.UUID
	CallID         uuid.UUID
	RunAt          time.Time
	Instruction    string
	ChainDepth     int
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

// GetFollowupByThreadID returns the follow-up that created a thread.
func (s *Store) GetFollowupByThreadID(ctx context.Context, threadID uuid.UUID) (Followup, error) {
	return scanFollowup(s.db.QueryRow(ctx, followupSelect+` WHERE thread_id = $1 AND deleted_at IS NULL`, threadID))
}

// FollowupAfter is the keyset position after the last follow-up of a page.
type FollowupAfter struct {
	Scheduled bool      `json:"scheduled"`
	RunAt     time.Time `json:"run_at"`
	ID        uuid.UUID `json:"id"`
}

// ListFollowups returns live follow-ups, scheduled first by run_at, then the rest newest first.
// A limit of 0 or less returns every live follow-up. after continues from that follow-up.
func (s *Store) ListFollowups(ctx context.Context, limit int, after *FollowupAfter) ([]Followup, error) {
	query := followupSelect + `
		WHERE deleted_at IS NULL
	`
	args := []any{}

	if after != nil {
		if after.Scheduled {
			query += `
				AND (
					(status = 'scheduled' AND (run_at, id) > ($1, $2))
					OR status <> 'scheduled'
				)
			`
		} else {
			query += `
				AND status <> 'scheduled'
				AND (run_at < $1 OR (run_at = $1 AND id > $2))
			`
		}

		args = append(args, after.RunAt, after.ID)
	}

	query += `
		ORDER BY CASE WHEN status = 'scheduled' THEN 0 ELSE 1 END,
		         CASE WHEN status = 'scheduled' THEN run_at END ASC,
		         run_at DESC, id ASC
	`

	if limit > 0 {
		query += fmt.Sprintf(` LIMIT $%d`, len(args)+1)

		args = append(args, limit)
	}

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list followups: %w", err)
	}

	return collect(rows, "list followups", scanFollowup)
}

// CountFollowups returns how many live follow-ups exist.
func (s *Store) CountFollowups(ctx context.Context) (int, error) {
	var n int

	err := s.db.QueryRow(ctx, `
		SELECT count(*)::int
		FROM followups
		WHERE deleted_at IS NULL
	`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count followups: %w", err)
	}

	return n, nil
}

// ListFollowupsByParent returns live follow-ups scheduled from a thread, by run_at.
func (s *Store) ListFollowupsByParent(ctx context.Context, parentID uuid.UUID) ([]Followup, error) {
	rows, err := s.db.Query(ctx, followupSelect+`
		WHERE parent_thread_id = $1 AND deleted_at IS NULL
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
			id, parent_thread_id, call_id, run_at, instruction, chain_depth, status
		) VALUES ($1, $2, $3, $4, $5, $6, 'scheduled')
	`, in.ID, in.ParentThreadID, in.CallID, in.RunAt, in.Instruction, in.ChainDepth)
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

// MarkFollowupFired records the thread created when a follow-up fired.
func (s *Store) MarkFollowupFired(ctx context.Context, id, threadID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE followups
		SET status = 'fired', thread_id = $2, updated_at = now()
		WHERE id = $1
	`, id, threadID)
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
		&rec.ID, &rec.ParentThreadID, &rec.CallID, &rec.RunAt, &rec.Instruction, &rec.ChainDepth, &rec.Status,
		&rec.ThreadID, &rec.JobID, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Followup{}, ErrNotFound
		}

		return Followup{}, err
	}

	return rec, nil
}
