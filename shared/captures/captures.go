// Package captures owns capture creation and status transitions (spec §5.2).
package captures

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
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
	ParentCaptureID  *uuid.UUID
	Attachments      []Attachment
}

// Service creates captures and applies lifecycle transitions.
type Service struct {
	store *store.Store
	jobs  *jobs.Client
}

// New returns a captures service. jobsClient may be set later with SetJobs.
func New(pool *pgxpool.Pool, jobsClient *jobs.Client) *Service {
	return NewStore(store.New(pool), jobsClient)
}

// NewStore returns a captures service over store.
func NewStore(st *store.Store, jobsClient *jobs.Client) *Service {
	return &Service{store: st, jobs: jobsClient}
}

// SetJobs attaches the River client used to enqueue the agent.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// Create inserts a capture, then waits or enqueues the agent. Creation is idempotent on ID.
func (s *Service) Create(ctx context.Context, in CreateInput) (Capture, bool, error) {
	tx, err := s.store.Begin(ctx)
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
	st := s.store.Using(tx)

	if err := validateCreate(in); err != nil {
		return Capture{}, false, err
	}

	if in.ID == uuid.Nil {
		in.ID = uuid.New()
	}

	if in.Trust == "" {
		in.Trust = "untrusted"
	}

	if in.Metadata == nil {
		in.Metadata = map[string]any{}
	}

	existing, err := getTx(ctx, st, in.ID)
	if err == nil {
		return existing, false, nil
	}

	if !errors.Is(err, ErrNotFound) {
		return Capture{}, false, err
	}

	if err := st.InsertCapture(ctx, store.CaptureInsert{
		ID:               in.ID,
		Source:           in.Source,
		Body:             in.Body,
		TranscriptSource: in.TranscriptSource,
		CapturedAt:       in.CapturedAt,
		CapturedTZ:       in.CapturedTZ,
		Metadata:         in.Metadata,
		Trust:            in.Trust,
		ParentCaptureID:  in.ParentCaptureID,
		Status:           string(StatusReceived),
	}); err != nil {
		return Capture{}, false, err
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

		if err := st.InsertCaptureAttachment(ctx, in.ID, store.AttachmentInsert{
			ID:          att.ID,
			Kind:        att.Kind,
			ContentType: att.ContentType,
		}); err != nil {
			return Capture{}, false, err
		}
	}

	next := nextAfterCreate(in)
	if err := s.transitionTx(ctx, st, in.ID, next, nil, kindNormal); err != nil {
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

	cap, err := getTx(ctx, st, in.ID)
	if err != nil {
		return Capture{}, false, err
	}

	return cap, true, nil
}

// Get returns a capture by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Capture, error) {
	return getTx(ctx, s.store, id)
}

// List returns captures whose captured_at is in [since, until), oldest first.
// A nil bound leaves that side open.
func (s *Service) List(ctx context.Context, since, until *time.Time) ([]Capture, error) {
	if since != nil && until != nil && !since.Before(*until) {
		return nil, fmt.Errorf("%w: since must be before until", ErrInvalid)
	}

	rows, err := s.store.ListCaptures(ctx, since, until)
	if err != nil {
		return nil, err
	}

	out := make([]Capture, 0, len(rows))
	for _, row := range rows {
		out = append(out, fromAPI(row))
	}

	return out, nil
}

// ListAPI returns captures in the HTTP schema, oldest first.
func (s *Service) ListAPI(ctx context.Context, since, until *time.Time) ([]apitypes.Capture, error) {
	if since != nil && until != nil && !since.Before(*until) {
		return nil, fmt.Errorf("%w: since must be before until", ErrInvalid)
	}

	return s.store.ListCaptures(ctx, since, until)
}

// Transition moves a capture to to, enforcing the §5.2 state machine.
func (s *Service) Transition(ctx context.Context, id uuid.UUID, to Status, reason *string) error {
	tx, err := s.store.Begin(ctx)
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
	return s.transitionTx(ctx, s.store.Using(tx), id, to, reason, kindNormal)
}

// Dismiss marks a non-final capture dismissed.
func (s *Service) Dismiss(ctx context.Context, id uuid.UUID) error {
	tx, err := s.store.Begin(ctx)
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
	return s.transitionTx(ctx, s.store.Using(tx), id, StatusDismissed, nil, kindDismiss)
}

// ReopenTx sends a capture back to queued without enqueueing a job.
func (s *Service) ReopenTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	st := s.store.Using(tx)

	cap, err := getForUpdate(ctx, st, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusQueued {
		if err := s.transitionTx(ctx, st, id, StatusQueued, nil, kindRequeue); err != nil {
			return err
		}
	} else if cap.ResolvedAt != nil {
		if err := st.ClearCaptureResolvedAt(ctx, id); err != nil {
			return err
		}
	}

	return nil
}

// Requeue sends any capture back to queued. The note is stored by clarifications.
func (s *Service) Requeue(ctx context.Context, id uuid.UUID, note string) error {
	tx, err := s.store.Begin(ctx)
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

// RequeueTx sends any capture back to queued on tx. note is ignored here;
// clarifications stores it as a synthetic answered question.
func (s *Service) RequeueTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, note string) error {
	st := s.store.Using(tx)

	cap, err := getForUpdate(ctx, st, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusQueued {
		if err := s.transitionTx(ctx, st, id, StatusQueued, nil, kindRequeue); err != nil {
			return err
		}
	} else if cap.ResolvedAt != nil {
		if err := st.ClearCaptureResolvedAt(ctx, id); err != nil {
			return err
		}
	}

	if err := s.EnqueueAgentTx(ctx, tx, id, "requeue"); err != nil {
		return err
	}

	return nil
}

// SetTranscript stores a device transcript and queues the capture for the agent.
func (s *Service) SetTranscript(ctx context.Context, id uuid.UUID, body, transcriptSource string) error {
	tx, err := s.store.Begin(ctx)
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
	st := s.store.Using(tx)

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

	cap, err := getForUpdate(ctx, st, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusAwaitingTranscript {
		return fmt.Errorf("%w: transcript requires awaiting_transcript, got %s", ErrIllegalTransition, cap.Status)
	}

	if err := st.UpdateCaptureTranscript(ctx, id, body, transcriptSource); err != nil {
		return err
	}

	if err := s.transitionTx(ctx, st, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgentTx(ctx, tx, id, "capture")
}

// ReleaseAttachmentsTx moves a capture from awaiting_attachments to queued and
// enqueues the agent when every image has been uploaded. It is a no-op otherwise.
func (s *Service) ReleaseAttachmentsTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	st := s.store.Using(tx)

	cap, err := getForUpdate(ctx, st, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusAwaitingAttachments {
		return nil
	}

	pending, err := st.CountPendingCaptureImages(ctx, id)
	if err != nil {
		return err
	}

	if pending > 0 {
		return nil
	}

	if err := s.transitionTx(ctx, st, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgentTx(ctx, tx, id, "capture")
}

// Retry requeues a failed capture.
func (s *Service) Retry(ctx context.Context, id uuid.UUID) (Capture, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return Capture{}, fmt.Errorf("begin retry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.store.Using(tx)

	cap, err := getForUpdate(ctx, st, id)
	if err != nil {
		return Capture{}, err
	}

	if cap.Status != StatusFailed {
		return Capture{}, fmt.Errorf("%w: retry requires failed, got %s", ErrIllegalTransition, cap.Status)
	}

	if err := s.transitionTx(ctx, st, id, StatusQueued, nil, kindNormal); err != nil {
		return Capture{}, err
	}

	if err := s.EnqueueAgentTx(ctx, tx, id, "retry"); err != nil {
		return Capture{}, err
	}

	cap, err = getTx(ctx, st, id)
	if err != nil {
		return Capture{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Capture{}, fmt.Errorf("commit retry: %w", err)
	}

	return cap, nil
}

func (s *Service) transitionTx(ctx context.Context, st *store.Store, id uuid.UUID, to Status, reason *string, kind transitionKind) error {
	cap, err := getForUpdate(ctx, st, id)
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

	if err := st.UpdateCaptureStatus(ctx, id, string(to), reason, resolved); err != nil {
		return err
	}

	return nil
}

// EnqueueAgentTx inserts an agent job on tx.
func (s *Service) EnqueueAgentTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, trigger string) error {
	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	return s.EnqueueAgentUndoTx(ctx, tx, id, trigger, nil)
}

// EnqueueAgentUndoTx inserts an agent job, optionally naming the call to reverse.
func (s *Service) EnqueueAgentUndoTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, trigger string, undoCallID *uuid.UUID) error {
	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	if err := s.jobs.InsertTx(ctx, tx, jobs.AgentArgs{CaptureID: id, Trigger: trigger, UndoCallID: undoCallID}, jobs.AgentInsertOpts()); err != nil {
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

func getTx(ctx context.Context, st *store.Store, id uuid.UUID) (Capture, error) {
	row, err := st.GetCapture(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Capture{}, ErrNotFound
		}

		return Capture{}, err
	}

	return fromAPI(row), nil
}

func getForUpdate(ctx context.Context, st *store.Store, id uuid.UUID) (Capture, error) {
	row, err := st.GetCaptureForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Capture{}, ErrNotFound
		}

		return Capture{}, err
	}

	return fromAPI(row), nil
}

func fromAPI(cap apitypes.Capture) Capture {
	return Capture{
		ID:               cap.Id,
		Source:           cap.Source,
		Body:             cap.Body,
		TranscriptSource: cap.TranscriptSource,
		CapturedAt:       cap.CapturedAt,
		CapturedTZ:       cap.CapturedTz,
		Metadata:         cap.Metadata,
		Trust:            cap.Trust,
		ParentCaptureID:  cap.ParentCaptureId,
		Status:           Status(cap.Status),
		StatusReason:     cap.StatusReason,
		ResolvedAt:       cap.ResolvedAt,
		CreatedAt:        cap.CreatedAt,
		UpdatedAt:        cap.UpdatedAt,
	}
}
