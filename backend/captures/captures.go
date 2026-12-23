// Package captures owns capture creation and status transitions (spec §5.2).
package captures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

var (
	// ErrNotFound is returned when the capture does not exist.
	ErrNotFound = errors.New("capture not found")
	// ErrIllegalTransition is returned when the state machine rejects a change.
	ErrIllegalTransition = errors.New("illegal capture transition")
	// ErrInvalid is returned for a malformed create request.
	ErrInvalid = errors.New("invalid capture")
)

// Attachment is a file listed at capture creation, before bytes arrive.
type Attachment struct {
	ID          uuid.UUID
	Kind        string
	ContentType string
}

// Capture is a stored capture row.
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
	Status           Status
	StatusReason     *string
	ResolvedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CreateInput is the data needed to insert a capture.
type CreateInput struct {
	ID               uuid.UUID
	Source           string
	Body             string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	Attachments      []Attachment
}

// Service creates captures and applies lifecycle transitions.
type Service struct {
	pool *pgxpool.Pool
	jobs *jobs.Client
}

// New returns a captures service. jobsClient may be set later with SetJobs.
func New(pool *pgxpool.Pool, jobsClient *jobs.Client) *Service {
	return &Service{pool: pool, jobs: jobsClient}
}

// SetJobs attaches the River client used to enqueue the agent.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// Create inserts a capture, then waits or enqueues the agent. Creation is idempotent on ID.
func (s *Service) Create(ctx context.Context, in CreateInput) (Capture, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Capture{}, false, fmt.Errorf("begin create: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cap, created, err := s.CreateTx(ctx, tx, in)
	if err != nil {
		return Capture{}, false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Capture{}, false, fmt.Errorf("commit create: %w", err)
	}

	return cap, created, nil
}

// CreateTx inserts a capture on tx. Creation is idempotent on ID.
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, in CreateInput) (Capture, bool, error) {
	if err := validateCreate(in); err != nil {
		return Capture{}, false, err
	}

	if in.ID == uuid.Nil {
		in.ID = uuid.New()
	}

	if in.Trust == "" {
		in.Trust = "trusted"
	}

	if in.Metadata == nil {
		in.Metadata = map[string]any{}
	}

	existing, err := getTx(ctx, tx, in.ID)
	if err == nil {
		return existing, false, nil
	}

	if !errors.Is(err, ErrNotFound) {
		return Capture{}, false, err
	}

	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return Capture{}, false, fmt.Errorf("%w: metadata: %v", ErrInvalid, err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO captures (
			id, source, body, transcript_source, captured_at, captured_tz,
			metadata, trust, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, in.ID, in.Source, in.Body, in.TranscriptSource, in.CapturedAt, in.CapturedTZ, meta, in.Trust, StatusReceived)
	if err != nil {
		return Capture{}, false, fmt.Errorf("insert capture: %w", err)
	}

	for _, att := range in.Attachments {
		if att.ID == uuid.Nil {
			att.ID = uuid.New()
		}

		if att.Kind != "audio" && att.Kind != "image" && att.Kind != "file" {
			return Capture{}, false, fmt.Errorf("%w: attachment kind", ErrInvalid)
		}

		if strings.TrimSpace(att.ContentType) == "" {
			return Capture{}, false, fmt.Errorf("%w: attachment content_type", ErrInvalid)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO attachments (id, capture_id, kind, content_type)
			VALUES ($1, $2, $3, $4)
		`, att.ID, in.ID, att.Kind, att.ContentType); err != nil {
			return Capture{}, false, fmt.Errorf("insert attachment: %w", err)
		}
	}

	next := nextAfterCreate(in)
	if err := s.transitionTx(ctx, tx, in.ID, next, nil, kindNormal); err != nil {
		return Capture{}, false, err
	}

	if next == StatusQueued {
		trigger := "capture"
		if in.Source == "followup" {
			trigger = "followup"
		}

		if err := s.EnqueueAgentTx(ctx, tx, in.ID, trigger); err != nil {
			return Capture{}, false, err
		}
	}

	cap, err := getTx(ctx, tx, in.ID)
	if err != nil {
		return Capture{}, false, err
	}

	return cap, true, nil
}

// Get returns a capture by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Capture, error) {
	return getTx(ctx, s.pool, id)
}

// List returns captures whose captured_at is in [since, until), oldest first.
// A nil bound leaves that side open.
func (s *Service) List(ctx context.Context, since, until *time.Time) ([]Capture, error) {
	if since != nil && until != nil && !since.Before(*until) {
		return nil, fmt.Errorf("%w: since must be before until", ErrInvalid)
	}

	rows, err := s.pool.Query(ctx, captureSelect+`
		WHERE deleted_at IS NULL
		  AND ($1::timestamptz IS NULL OR captured_at >= $1)
		  AND ($2::timestamptz IS NULL OR captured_at < $2)
		ORDER BY captured_at ASC, created_at ASC, id ASC
	`, since, until)
	if err != nil {
		return nil, fmt.Errorf("list captures: %w", err)
	}
	defer rows.Close()

	var out []Capture

	for rows.Next() {
		cap, err := scanCapture(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, cap)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list captures: %w", err)
	}

	if out == nil {
		out = []Capture{}
	}

	return out, nil
}

// Transition moves a capture to to, enforcing the §5.2 state machine.
func (s *Service) Transition(ctx context.Context, id uuid.UUID, to Status, reason *string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transition: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.TransitionTx(ctx, tx, id, to, reason); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transition: %w", err)
	}

	return nil
}

// TransitionTx moves a capture to to on tx, enforcing the §5.2 state machine.
func (s *Service) TransitionTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, to Status, reason *string) error {
	return s.transitionTx(ctx, tx, id, to, reason, kindNormal)
}

// Dismiss marks a non-final capture dismissed.
func (s *Service) Dismiss(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin dismiss: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.DismissTx(ctx, tx, id); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit dismiss: %w", err)
	}

	return nil
}

// DismissTx marks a non-final capture dismissed on tx.
func (s *Service) DismissTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return s.transitionTx(ctx, tx, id, StatusDismissed, nil, kindDismiss)
}

// Requeue sends any capture back to queued and stores note in metadata.notes[].
// Ticket 025 will migrate those notes onto a synthetic clarification.
func (s *Service) Requeue(ctx context.Context, id uuid.UUID, note string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin requeue: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.RequeueTx(ctx, tx, id, note); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit requeue: %w", err)
	}

	return nil
}

// RequeueTx sends any capture back to queued on tx and stores note in metadata.notes[].
func (s *Service) RequeueTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, note string) error {
	cap, err := getForUpdate(ctx, tx, id)
	if err != nil {
		return err
	}

	if err := appendNote(ctx, tx, cap, note); err != nil {
		return err
	}

	if cap.Status != StatusQueued {
		if err := s.transitionTx(ctx, tx, id, StatusQueued, nil, kindRequeue); err != nil {
			return err
		}
	} else if cap.ResolvedAt != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE captures SET resolved_at = NULL, updated_at = now() WHERE id = $1
		`, id); err != nil {
			return fmt.Errorf("clear resolved_at: %w", err)
		}
	}

	if err := s.EnqueueAgentTx(ctx, tx, id, "requeue"); err != nil {
		return err
	}

	return nil
}

// SetTranscript stores a device transcript and queues the capture for the agent.
func (s *Service) SetTranscript(ctx context.Context, id uuid.UUID, body, transcriptSource string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transcript: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.SetTranscriptTx(ctx, tx, id, body, transcriptSource); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transcript: %w", err)
	}

	return nil
}

// SetTranscriptTx stores a device transcript on tx and queues the capture for the agent.
func (s *Service) SetTranscriptTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, body, transcriptSource string) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return fmt.Errorf("%w: body is required", ErrInvalid)
	}

	if transcriptSource == "" {
		transcriptSource = "device"
	}

	if transcriptSource != "device" {
		return fmt.Errorf("%w: transcript_source", ErrInvalid)
	}

	cap, err := getForUpdate(ctx, tx, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusAwaitingTranscript {
		return fmt.Errorf("%w: transcript requires awaiting_transcript, got %s", ErrIllegalTransition, cap.Status)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE captures
		SET body = $2, transcript_source = $3, updated_at = now()
		WHERE id = $1
	`, id, body, transcriptSource); err != nil {
		return fmt.Errorf("store transcript: %w", err)
	}

	if err := s.transitionTx(ctx, tx, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgentTx(ctx, tx, id, "capture")
}

// ReleaseAttachmentsTx moves a capture from awaiting_attachments to queued and
// enqueues the agent when every image has been uploaded. It is a no-op otherwise.
func (s *Service) ReleaseAttachmentsTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	cap, err := getForUpdate(ctx, tx, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusAwaitingAttachments {
		return nil
	}

	var pending int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM attachments
		WHERE capture_id = $1 AND kind = 'image' AND uploaded_at IS NULL
	`, id).Scan(&pending); err != nil {
		return fmt.Errorf("count pending images: %w", err)
	}

	if pending > 0 {
		return nil
	}

	if err := s.transitionTx(ctx, tx, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgentTx(ctx, tx, id, "capture")
}

// Retry requeues a failed capture.
func (s *Service) Retry(ctx context.Context, id uuid.UUID) (Capture, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Capture{}, fmt.Errorf("begin retry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cap, err := getForUpdate(ctx, tx, id)
	if err != nil {
		return Capture{}, err
	}

	if cap.Status != StatusFailed {
		return Capture{}, fmt.Errorf("%w: retry requires failed, got %s", ErrIllegalTransition, cap.Status)
	}

	if err := s.transitionTx(ctx, tx, id, StatusQueued, nil, kindNormal); err != nil {
		return Capture{}, err
	}

	if err := s.EnqueueAgentTx(ctx, tx, id, "retry"); err != nil {
		return Capture{}, err
	}

	cap, err = getTx(ctx, tx, id)
	if err != nil {
		return Capture{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Capture{}, fmt.Errorf("commit retry: %w", err)
	}

	return cap, nil
}

func (s *Service) transitionTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, to Status, reason *string, kind transitionKind) error {
	cap, err := getForUpdate(ctx, tx, id)
	if err != nil {
		return err
	}

	if !legalTransition(cap.Status, to, kind) {
		return fmt.Errorf("%w: %s -> %s", ErrIllegalTransition, cap.Status, to)
	}

	var resolved any
	if to.Final() {
		resolved = time.Now().UTC()
	}

	if _, err := tx.Exec(ctx, `
		UPDATE captures
		SET status = $2, status_reason = $3, resolved_at = $4, updated_at = now()
		WHERE id = $1
	`, id, to, reason, resolved); err != nil {
		return fmt.Errorf("update capture status: %w", err)
	}

	return nil
}

// EnqueueAgentTx inserts an agent job on tx.
func (s *Service) EnqueueAgentTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, trigger string) error {
	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	if err := s.jobs.InsertTx(ctx, tx, jobs.AgentArgs{CaptureID: id, Trigger: trigger}, jobs.AgentInsertOpts()); err != nil {
		return err
	}

	return nil
}

func nextAfterCreate(in CreateInput) Status {
	if in.Source == "voice" && strings.TrimSpace(in.Body) == "" {
		return StatusAwaitingTranscript
	}

	for _, att := range in.Attachments {
		if att.Kind == "image" {
			return StatusAwaitingAttachments
		}
	}

	return StatusQueued
}

func validateCreate(in CreateInput) error {
	if strings.TrimSpace(in.Source) == "" {
		return fmt.Errorf("%w: source is required", ErrInvalid)
	}

	if in.CapturedAt.IsZero() {
		return fmt.Errorf("%w: captured_at is required", ErrInvalid)
	}

	if strings.TrimSpace(in.CapturedTZ) == "" {
		return fmt.Errorf("%w: captured_tz is required", ErrInvalid)
	}

	if _, err := time.LoadLocation(in.CapturedTZ); err != nil {
		return fmt.Errorf("%w: captured_tz: %v", ErrInvalid, err)
	}

	if in.TranscriptSource != nil && *in.TranscriptSource != "device" {
		return fmt.Errorf("%w: transcript_source", ErrInvalid)
	}

	if in.Trust != "" && in.Trust != "trusted" && in.Trust != "untrusted" {
		return fmt.Errorf("%w: trust", ErrInvalid)
	}

	return nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

func getTx(ctx context.Context, q querier, id uuid.UUID) (Capture, error) {
	return scanCapture(q.QueryRow(ctx, captureSelect+` WHERE id = $1 AND deleted_at IS NULL`, id))
}

func getForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Capture, error) {
	return scanCapture(tx.QueryRow(ctx, captureSelect+` WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
}

const captureSelect = `
	SELECT id, source, body, transcript_source, captured_at, captured_tz, metadata,
	       trust, parent_capture_id, status, status_reason, resolved_at, created_at, updated_at
	FROM captures
`

func scanCapture(row rowScanner) (Capture, error) {
	var (
		cap    Capture
		meta   []byte
		status string
	)

	err := row.Scan(
		&cap.ID, &cap.Source, &cap.Body, &cap.TranscriptSource, &cap.CapturedAt, &cap.CapturedTZ, &meta,
		&cap.Trust, &cap.ParentCaptureID, &status, &cap.StatusReason, &cap.ResolvedAt, &cap.CreatedAt, &cap.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Capture{}, ErrNotFound
		}

		return Capture{}, fmt.Errorf("scan capture: %w", err)
	}

	cap.Status = Status(status)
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

func appendNote(ctx context.Context, tx pgx.Tx, cap Capture, note string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		return nil
	}

	notes := []any{}

	if raw, ok := cap.Metadata["notes"]; ok {
		if existing, ok := raw.([]any); ok {
			notes = existing
		}
	}

	notes = append(notes, note)
	cap.Metadata["notes"] = notes

	meta, err := json.Marshal(cap.Metadata)
	if err != nil {
		return fmt.Errorf("encode metadata: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE captures SET metadata = $2, updated_at = now() WHERE id = $1
	`, cap.ID, meta); err != nil {
		return fmt.Errorf("store requeue note: %w", err)
	}

	return nil
}
