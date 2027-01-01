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

const threadSelect = `
	SELECT id, source, transcript_source, captured_at, captured_tz, metadata,
	       trust, parent_thread_id, status, status_reason, summary, summary_stage, summary_job_id,
	       resolved_at, created_at, updated_at
	FROM threads
`

// Thread is a row from the threads table.
type Thread struct {
	ID               uuid.UUID
	Source           string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentThreadID   *uuid.UUID
	Status           string
	StatusReason     *string
	Summary          *string
	SummaryStage     *string
	SummaryJobID     *int64
	ResolvedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ThreadInsert is the data needed to insert a thread row.
type ThreadInsert struct {
	ID               uuid.UUID
	Source           string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentThreadID   *uuid.UUID
	Status           string
}

// AttachmentInsert is a file listed at thread creation.
type AttachmentInsert struct {
	ID          uuid.UUID
	Kind        string
	ContentType string
}

type rowScanner interface {
	Scan(dest ...any) error
}

// GetThread returns a live thread by ID.
func (s *Store) GetThread(ctx context.Context, id uuid.UUID) (Thread, error) {
	return scanThread(s.db.QueryRow(ctx, threadSelect+` WHERE id = $1 AND deleted_at IS NULL`, id))
}

// GetThreadForUpdate returns a live thread by ID and locks the row.
func (s *Store) GetThreadForUpdate(ctx context.Context, id uuid.UUID) (Thread, error) {
	return scanThread(s.db.QueryRow(ctx, threadSelect+` WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
}

// ThreadAfter is the keyset position after the last thread of a page.
type ThreadAfter struct {
	CapturedAt time.Time `json:"captured_at"`
	CreatedAt  time.Time `json:"created_at"`
	ID         uuid.UUID `json:"id"`
}

// ListThreads returns threads whose captured_at is in [since, until), newest first.
// A nil status keeps every status. A limit of 0 or less returns every matching thread. after continues from that thread.
func (s *Store) ListThreads(ctx context.Context, since, until *time.Time, status *string, limit int, after *ThreadAfter) ([]Thread, error) {
	query := threadSelect + `
		WHERE deleted_at IS NULL
		  AND ($1::timestamptz IS NULL OR captured_at >= $1)
		  AND ($2::timestamptz IS NULL OR captured_at < $2)
		  AND ($3::text IS NULL OR status = $3)
	`
	args := []any{since, until, status}

	if after != nil {
		query += ` AND (captured_at, created_at, id) < ($4, $5, $6)`

		args = append(args, after.CapturedAt, after.CreatedAt, after.ID)
	}

	query += ` ORDER BY captured_at DESC, created_at DESC, id DESC`

	if limit > 0 {
		query += fmt.Sprintf(` LIMIT $%d`, len(args)+1)

		args = append(args, limit)
	}

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list threads: %w", err)
	}

	return collect(rows, "list threads", scanThread)
}

// CountThreads returns how many live threads match the same filters as ListThreads.
func (s *Store) CountThreads(ctx context.Context, since, until *time.Time, status *string) (int, error) {
	var n int

	err := s.db.QueryRow(ctx, `
		SELECT count(*)::int
		FROM threads
		WHERE deleted_at IS NULL
		  AND ($1::timestamptz IS NULL OR captured_at >= $1)
		  AND ($2::timestamptz IS NULL OR captured_at < $2)
		  AND ($3::text IS NULL OR status = $3)
	`, since, until, status).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count threads: %w", err)
	}

	return n, nil
}

// InsertThread inserts a thread row.
func (s *Store) InsertThread(ctx context.Context, in ThreadInsert) error {
	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return fmt.Errorf("encode metadata: %w", err)
	}

	_, err = s.db.Exec(ctx, `
		INSERT INTO threads (
			id, source, transcript_source, captured_at, captured_tz,
			metadata, trust, parent_thread_id, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, in.ID, in.Source, in.TranscriptSource, in.CapturedAt, in.CapturedTZ, meta, in.Trust, in.ParentThreadID, in.Status)
	if err != nil {
		return fmt.Errorf("insert thread: %w", err)
	}

	return nil
}

// InsertThreadAttachment inserts an attachment placeholder for a thread.
func (s *Store) InsertThreadAttachment(ctx context.Context, threadID uuid.UUID, att AttachmentInsert) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO attachments (id, thread_id, kind, content_type)
		VALUES ($1, $2, $3, $4)
	`, att.ID, threadID, att.Kind, att.ContentType)
	if err != nil {
		return fmt.Errorf("insert attachment: %w", err)
	}

	return nil
}

// UpdateThreadStatus sets status, reason and resolved_at.
func (s *Store) UpdateThreadStatus(ctx context.Context, id uuid.UUID, status string, reason *string, resolved any) error {
	_, err := s.db.Exec(ctx, `
		UPDATE threads
		SET status = $2, status_reason = $3, resolved_at = $4, updated_at = now()
		WHERE id = $1
	`, id, status, reason, resolved)
	if err != nil {
		return fmt.Errorf("update thread status: %w", err)
	}

	return nil
}

// ClearThreadResolvedAt clears resolved_at on a queued thread.
func (s *Store) ClearThreadResolvedAt(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE threads SET resolved_at = NULL, updated_at = now() WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("clear resolved_at: %w", err)
	}

	return nil
}

// UpdateThreadSummary stores a sidebar summary without bumping updated_at.
func (s *Store) UpdateThreadSummary(ctx context.Context, id uuid.UUID, summary, stage string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE threads
		SET summary = $2, summary_stage = $3
		WHERE id = $1
	`, id, summary, stage)
	if err != nil {
		return fmt.Errorf("update thread summary: %w", err)
	}

	return nil
}

// SetThreadSummaryJobID stores the pending refine job ID.
func (s *Store) SetThreadSummaryJobID(ctx context.Context, id uuid.UUID, jobID *int64) error {
	_, err := s.db.Exec(ctx, `
		UPDATE threads SET summary_job_id = $2 WHERE id = $1
	`, id, jobID)
	if err != nil {
		return fmt.Errorf("set summary job id: %w", err)
	}

	return nil
}

// UpdateThreadTranscript stores the transcript source.
func (s *Store) UpdateThreadTranscript(ctx context.Context, id uuid.UUID, transcriptSource string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE threads
		SET transcript_source = $2, updated_at = now()
		WHERE id = $1
	`, id, transcriptSource)
	if err != nil {
		return fmt.Errorf("store transcript: %w", err)
	}

	return nil
}

// CountPendingThreadImages counts image attachments that have not been uploaded.
func (s *Store) CountPendingThreadImages(ctx context.Context, threadID uuid.UUID) (int, error) {
	var pending int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM attachments
		WHERE thread_id = $1 AND kind = 'image' AND uploaded_at IS NULL
	`, threadID).Scan(&pending); err != nil {
		return 0, fmt.Errorf("count pending images: %w", err)
	}

	return pending, nil
}

// ThreadHasReplyImages reports whether the thread has a user turn after the opening message.
func (s *Store) ThreadHasReplyImages(ctx context.Context, threadID uuid.UUID) (bool, error) {
	n, err := s.CountThreadMessages(ctx, threadID)
	if err != nil {
		return false, err
	}

	return n > 1, nil
}

func scanThread(row rowScanner) (Thread, error) {
	var (
		cap  Thread
		meta []byte
	)

	err := row.Scan(
		&cap.ID, &cap.Source, &cap.TranscriptSource, &cap.CapturedAt, &cap.CapturedTZ, &meta,
		&cap.Trust, &cap.ParentThreadID, &cap.Status, &cap.StatusReason, &cap.Summary, &cap.SummaryStage, &cap.SummaryJobID,
		&cap.ResolvedAt, &cap.CreatedAt, &cap.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Thread{}, ErrNotFound
		}

		return Thread{}, fmt.Errorf("scan thread: %w", err)
	}

	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &cap.Metadata); err != nil {
			return Thread{}, fmt.Errorf("decode metadata: %w", err)
		}
	}

	if cap.Metadata == nil {
		cap.Metadata = map[string]any{}
	}

	return cap, nil
}
