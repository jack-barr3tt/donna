// Package captures owns capture creation and status transitions.
package captures

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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

type createResult struct {
	cap     Capture
	created bool
}

// New returns a captures service. jobsClient may be set later with SetJobs.
func New(pool *pgxpool.Pool, jobsClient *jobs.Client) *Service {
	return NewStore(store.New(pool), jobsClient)
}

// NewStore returns a captures service over store.
func NewStore(st *store.Store, jobsClient *jobs.Client) *Service {
	return &Service{store: st, jobs: jobsClient}
}

// Using returns a service that runs on st.
func (s *Service) Using(st *store.Store) *Service {
	c := *s
	c.store = st

	return &c
}

// SetJobs attaches the River client used to enqueue the agent.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

func (s *Service) inTx(ctx context.Context, fn func(*Service) error) error {
	return s.store.InTx(ctx, func(st *store.Store) error {
		return fn(s.Using(st))
	})
}

// Create inserts a capture, then waits or enqueues the agent. Creation is idempotent on ID.
func (s *Service) Create(ctx context.Context, in CreateInput) (Capture, bool, error) {
	got, err := store.InTx(ctx, s.store, func(st *store.Store) (createResult, error) {
		cap, created, err := s.Using(st).create(ctx, in)
		return createResult{cap: cap, created: created}, err
	})

	return got.cap, got.created, err
}

func (s *Service) create(ctx context.Context, in CreateInput) (Capture, bool, error) {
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

	existing, err := getCapture(ctx, s.store, in.ID)
	if err == nil {
		return existing, false, nil
	}

	if !errors.Is(err, ErrNotFound) {
		return Capture{}, false, err
	}

	if err := s.store.InsertCapture(ctx, store.CaptureInsert{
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

		if err := s.store.InsertCaptureAttachment(ctx, in.ID, store.AttachmentInsert{
			ID:          att.ID,
			Kind:        att.Kind,
			ContentType: att.ContentType,
		}); err != nil {
			return Capture{}, false, err
		}
	}

	next := nextAfterCreate(in)
	if err := s.transition(ctx, in.ID, next, nil, kindNormal); err != nil {
		return Capture{}, false, err
	}

	if next == StatusQueued {
		trigger := "capture"
		if in.Source == "followup" {
			trigger = "followup"
		}

		if err := s.EnqueueAgent(ctx, in.ID, trigger); err != nil {
			return Capture{}, false, err
		}
	}

	cap, err := getCapture(ctx, s.store, in.ID)
	if err != nil {
		return Capture{}, false, err
	}

	return cap, true, nil
}

// Get returns a capture by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Capture, error) {
	return getCapture(ctx, s.store, id)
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
		out = append(out, fromStore(row))
	}

	return out, nil
}

// Transition moves a capture to to, enforcing the capture state machine.
func (s *Service) Transition(ctx context.Context, id uuid.UUID, to Status, reason *string) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.transition(ctx, id, to, reason, kindNormal)
	})
}

// Dismiss marks a non-final capture dismissed.
func (s *Service) Dismiss(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.transition(ctx, id, StatusDismissed, nil, kindDismiss)
	})
}

// Requeue sends any capture back to queued. The note is stored by clarifications.
func (s *Service) Requeue(ctx context.Context, id uuid.UUID, note string) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.requeue(ctx, id, note)
	})
}

func (s *Service) requeue(ctx context.Context, id uuid.UUID, note string) error {
	cap, err := getForUpdate(ctx, s.store, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusQueued {
		if err := s.transition(ctx, id, StatusQueued, nil, kindRequeue); err != nil {
			return err
		}
	} else if cap.ResolvedAt != nil {
		if err := s.store.ClearCaptureResolvedAt(ctx, id); err != nil {
			return err
		}
	}

	return s.EnqueueAgent(ctx, id, "requeue")
}

// SetTranscript stores a device transcript and queues the capture for the agent.
func (s *Service) SetTranscript(ctx context.Context, id uuid.UUID, body, transcriptSource string) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.setTranscript(ctx, id, body, transcriptSource)
	})
}

func (s *Service) setTranscript(ctx context.Context, id uuid.UUID, body, transcriptSource string) error {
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

	cap, err := getForUpdate(ctx, s.store, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusAwaitingTranscript {
		return fmt.Errorf("%w: transcript requires awaiting_transcript, got %s", ErrIllegalTransition, cap.Status)
	}

	if err := s.store.UpdateCaptureTranscript(ctx, id, body, transcriptSource); err != nil {
		return err
	}

	if err := s.transition(ctx, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgent(ctx, id, "capture")
}

// ReleaseAttachments moves a capture from awaiting_attachments to queued and
// enqueues the agent when every image has been uploaded. It is a no-op otherwise.
func (s *Service) ReleaseAttachments(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.releaseAttachments(ctx, id)
	})
}

func (s *Service) releaseAttachments(ctx context.Context, id uuid.UUID) error {
	cap, err := getForUpdate(ctx, s.store, id)
	if err != nil {
		return err
	}

	if cap.Status != StatusAwaitingAttachments {
		return nil
	}

	pending, err := s.store.CountPendingCaptureImages(ctx, id)
	if err != nil {
		return err
	}

	if pending > 0 {
		return nil
	}

	if err := s.transition(ctx, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgent(ctx, id, "capture")
}

// Retry requeues a failed capture.
func (s *Service) Retry(ctx context.Context, id uuid.UUID) (Capture, error) {
	return store.InTx(ctx, s.store, func(st *store.Store) (Capture, error) {
		return s.Using(st).retry(ctx, id)
	})
}

func (s *Service) retry(ctx context.Context, id uuid.UUID) (Capture, error) {
	cap, err := getForUpdate(ctx, s.store, id)
	if err != nil {
		return Capture{}, err
	}

	if cap.Status != StatusFailed {
		return Capture{}, fmt.Errorf("%w: retry requires failed, got %s", ErrIllegalTransition, cap.Status)
	}

	if err := s.transition(ctx, id, StatusQueued, nil, kindNormal); err != nil {
		return Capture{}, err
	}

	if err := s.EnqueueAgent(ctx, id, "retry"); err != nil {
		return Capture{}, err
	}

	return getCapture(ctx, s.store, id)
}

func (s *Service) transition(ctx context.Context, id uuid.UUID, to Status, reason *string, kind transitionKind) error {
	cap, err := getForUpdate(ctx, s.store, id)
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

	return s.store.UpdateCaptureStatus(ctx, id, string(to), reason, resolved)
}

// EnqueueAgent inserts an agent job in the current transaction.
func (s *Service) EnqueueAgent(ctx context.Context, id uuid.UUID, trigger string) error {
	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	return s.jobs.Insert(ctx, s.store, jobs.AgentArgs{CaptureID: id, Trigger: trigger}, jobs.AgentInsertOpts())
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

func getCapture(ctx context.Context, st *store.Store, id uuid.UUID) (Capture, error) {
	row, err := st.GetCapture(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Capture{}, ErrNotFound
		}

		return Capture{}, err
	}

	return fromStore(row), nil
}

func getForUpdate(ctx context.Context, st *store.Store, id uuid.UUID) (Capture, error) {
	row, err := st.GetCaptureForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Capture{}, ErrNotFound
		}

		return Capture{}, err
	}

	return fromStore(row), nil
}

func fromStore(cap store.Capture) Capture {
	return Capture{
		ID:               cap.ID,
		Source:           cap.Source,
		Body:             cap.Body,
		TranscriptSource: cap.TranscriptSource,
		CapturedAt:       cap.CapturedAt,
		CapturedTZ:       cap.CapturedTZ,
		Metadata:         cap.Metadata,
		Trust:            cap.Trust,
		ParentCaptureID:  cap.ParentCaptureID,
		Status:           Status(cap.Status),
		StatusReason:     cap.StatusReason,
		ResolvedAt:       cap.ResolvedAt,
		CreatedAt:        cap.CreatedAt,
		UpdatedAt:        cap.UpdatedAt,
	}
}
