// Package threads owns thread creation and status transitions.
package threads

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
	// ErrNotFound is returned when the thread does not exist.
	ErrNotFound = errors.New("thread not found")
	// ErrIllegalTransition is returned when the state machine rejects a change.
	ErrIllegalTransition = errors.New("illegal thread transition")
	// ErrInvalid is returned for a malformed create request.
	ErrInvalid = errors.New("invalid thread")
)

// Attachment is a file listed at thread creation, before bytes arrive.
type Attachment struct {
	ID          uuid.UUID
	Kind        string
	ContentType string
}

// Thread is a stored thread row.
type Thread struct {
	ID               uuid.UUID
	Source           string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentThreadID   *uuid.UUID
	Status           Status
	StatusReason     *string
	Summary          *string
	SummaryStage     *string
	SummaryJobID     *int64
	ResolvedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CreateInput is the data needed to insert a thread.
type CreateInput struct {
	ID               uuid.UUID
	Source           string
	Body             string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentThreadID   *uuid.UUID
	Attachments      []Attachment
}

// Service creates threads and applies lifecycle transitions.
type Service struct {
	store       *store.Store
	jobs        *jobs.Client
	summaries   bool
	summaryIdle time.Duration
}

type createResult struct {
	cap     Thread
	created bool
}

// New returns a threads service. jobsClient may be set later with SetJobs.
func New(pool *pgxpool.Pool, jobsClient *jobs.Client) *Service {
	return NewStore(store.New(pool), jobsClient)
}

// NewStore returns a threads service over store.
func NewStore(st *store.Store, jobsClient *jobs.Client) *Service {
	return &Service{store: st, jobs: jobsClient, summaries: true}
}

// SetSummaries enables or disables enqueueing thread summary jobs.
func (s *Service) SetSummaries(enabled bool) {
	s.summaries = enabled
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

// SetSummaryIdle sets how long a thread must stay idle before a refined summary.
func (s *Service) SetSummaryIdle(idle time.Duration) {
	s.summaryIdle = idle
}

func (s *Service) idleAfter() time.Duration {
	if s.summaryIdle > 0 {
		return s.summaryIdle
	}

	return time.Hour
}

func (s *Service) inTx(ctx context.Context, fn func(*Service) error) error {
	return s.store.InTx(ctx, func(st *store.Store) error {
		return fn(s.Using(st))
	})
}

// Create inserts a thread, then waits or enqueues the agent. Creation is idempotent on ID.
func (s *Service) Create(ctx context.Context, in CreateInput) (Thread, bool, error) {
	got, err := store.InTx(ctx, s.store, func(st *store.Store) (createResult, error) {
		cap, created, err := s.Using(st).create(ctx, in)
		return createResult{cap: cap, created: created}, err
	})

	return got.cap, got.created, err
}

func (s *Service) create(ctx context.Context, in CreateInput) (Thread, bool, error) {
	if err := validateCreate(in); err != nil {
		return Thread{}, false, err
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

	existing, err := getThread(ctx, s.store, in.ID)
	if err == nil {
		return existing, false, nil
	}

	if !errors.Is(err, ErrNotFound) {
		return Thread{}, false, err
	}

	if err := s.store.InsertThread(ctx, store.ThreadInsert{
		ID:               in.ID,
		Source:           in.Source,
		TranscriptSource: in.TranscriptSource,
		CapturedAt:       in.CapturedAt,
		CapturedTZ:       in.CapturedTZ,
		Metadata:         in.Metadata,
		Trust:            in.Trust,
		ParentThreadID:   in.ParentThreadID,
		Status:           string(StatusReceived),
	}); err != nil {
		return Thread{}, false, err
	}

	messageID := uuid.New()
	if err := s.store.InsertMessage(ctx, store.Message{
		ID:        messageID,
		ThreadID:  in.ID,
		Role:      store.MessageRoleUser,
		Body:      in.Body,
		CreatedAt: in.CapturedAt,
	}); err != nil {
		return Thread{}, false, err
	}

	if err := s.insertAttachments(ctx, in.ID, messageID, in.Attachments); err != nil {
		return Thread{}, false, err
	}

	next := nextAfterCreate(in)
	if err := s.transition(ctx, in.ID, next, nil, kindNormal); err != nil {
		return Thread{}, false, err
	}

	if next == StatusQueued {
		trigger := "thread"
		if in.Source == "followup" {
			trigger = "followup"
		}

		if err := s.EnqueueAgent(ctx, in.ID, trigger); err != nil {
			return Thread{}, false, err
		}
	}

	cap, err := getThread(ctx, s.store, in.ID)
	if err != nil {
		return Thread{}, false, err
	}

	return cap, true, nil
}

// Get returns a thread by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Thread, error) {
	return getThread(ctx, s.store, id)
}

// List returns threads whose captured_at is in [since, until), newest first.
// A nil bound leaves that side open. A nil status keeps every status. A limit of 0 or less returns every matching thread.
func (s *Service) List(ctx context.Context, since, until *time.Time, status *string, limit int, after *store.ThreadAfter) ([]Thread, error) {
	if err := validListFilter(since, until, status); err != nil {
		return nil, err
	}

	rows, err := s.store.ListThreads(ctx, since, until, status, limit, after)
	if err != nil {
		return nil, err
	}

	out := make([]Thread, 0, len(rows))
	for _, row := range rows {
		out = append(out, fromStore(row))
	}

	return out, nil
}

// Count returns how many threads match the same filters as List.
func (s *Service) Count(ctx context.Context, since, until *time.Time, status *string) (int, error) {
	if err := validListFilter(since, until, status); err != nil {
		return 0, err
	}

	return s.store.CountThreads(ctx, since, until, status)
}

func validListFilter(since, until *time.Time, status *string) error {
	if since != nil && until != nil && !since.Before(*until) {
		return fmt.Errorf("%w: since must be before until", ErrInvalid)
	}

	if status != nil && !ValidStatus(*status) {
		return fmt.Errorf("%w: invalid status", ErrInvalid)
	}

	return nil
}

// Transition moves a thread to to, enforcing the thread state machine.
func (s *Service) Transition(ctx context.Context, id uuid.UUID, to Status, reason *string) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.transition(ctx, id, to, reason, kindNormal)
	})
}

// Dismiss marks a non-final thread dismissed.
func (s *Service) Dismiss(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.transition(ctx, id, StatusDismissed, nil, kindDismiss)
	})
}

// Send stores a later user message and queues the agent.
// A body or attachments are stored as a user message. Image attachments wait
// for upload before the agent is queued. An empty body is allowed while the
// thread is paused, or when attachments are present.
// Send is refused while the thread is queued, thinking or executing.
func (s *Service) Send(ctx context.Context, id uuid.UUID, body string, attachments []Attachment) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.send(ctx, id, body, attachments)
	})
}

func (s *Service) send(ctx context.Context, id uuid.UUID, body string, attachments []Attachment) error {
	thread, err := getForUpdate(ctx, s.store, id)
	if err != nil {
		return err
	}

	switch thread.Status {
	case StatusQueued, StatusThinking, StatusExecuting:
		return fmt.Errorf("%w: send refused while %s", ErrIllegalTransition, thread.Status)
	}

	body = strings.TrimSpace(body)
	if body == "" && thread.Status != StatusPaused && len(attachments) == 0 {
		return fmt.Errorf("%w: body is required", ErrInvalid)
	}

	if body != "" || len(attachments) > 0 {
		messageID := uuid.New()
		if err := s.store.InsertMessage(ctx, store.Message{
			ID:       messageID,
			ThreadID: thread.ID,
			Role:     store.MessageRoleUser,
			Body:     body,
		}); err != nil {
			return err
		}

		if err := s.insertAttachments(ctx, id, messageID, attachments); err != nil {
			return err
		}
	}

	next := StatusQueued

	for _, att := range attachments {
		if att.Kind == "image" {
			next = StatusAwaitingAttachments
			break
		}
	}

	if err := s.transition(ctx, id, next, nil, kindSend); err != nil {
		return err
	}

	if next != StatusQueued {
		return nil
	}

	return s.EnqueueAgent(ctx, id, "reply")
}

func (s *Service) insertAttachments(ctx context.Context, threadID, messageID uuid.UUID, attachments []Attachment) error {
	for _, att := range attachments {
		if att.ID == uuid.Nil {
			att.ID = uuid.New()
		}

		if att.Kind != "audio" && att.Kind != "image" && att.Kind != "file" {
			return fmt.Errorf("%w: attachment kind", ErrInvalid)
		}

		if strings.TrimSpace(att.ContentType) == "" {
			return fmt.Errorf("%w: attachment content_type", ErrInvalid)
		}

		if err := s.store.InsertThreadAttachment(ctx, threadID, messageID, store.AttachmentInsert{
			ID:          att.ID,
			Kind:        att.Kind,
			ContentType: att.ContentType,
		}); err != nil {
			return err
		}
	}

	return nil
}

// ListOpeningBodies returns the opening user turn for each thread.
func (s *Service) ListOpeningBodies(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return s.store.ListOpeningBodies(ctx, ids)
}

// ListMessages returns live turns on a thread, oldest first.
func (s *Service) ListMessages(ctx context.Context, threadID uuid.UUID) ([]store.Message, error) {
	return s.store.ListMessagesByThreadIDs(ctx, []uuid.UUID{threadID})
}

// SetTranscript stores a device transcript and queues the thread for the agent.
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

	if err := s.store.UpdateThreadTranscript(ctx, id, transcriptSource); err != nil {
		return err
	}

	if err := s.store.UpdateFirstMessageBody(ctx, id, body); err != nil {
		return err
	}

	if err := s.transition(ctx, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgent(ctx, id, "thread")
}

// ReleaseAttachments moves a thread from awaiting_attachments to queued and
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

	pending, err := s.store.CountPendingThreadImages(ctx, id)
	if err != nil {
		return err
	}

	if pending > 0 {
		return nil
	}

	if err := s.transition(ctx, id, StatusQueued, nil, kindNormal); err != nil {
		return err
	}

	return s.EnqueueAgent(ctx, id, "thread")
}

// Retry queues a failed thread for the agent again.
func (s *Service) Retry(ctx context.Context, id uuid.UUID) (Thread, error) {
	return store.InTx(ctx, s.store, func(st *store.Store) (Thread, error) {
		return s.Using(st).retry(ctx, id)
	})
}

func (s *Service) retry(ctx context.Context, id uuid.UUID) (Thread, error) {
	cap, err := getForUpdate(ctx, s.store, id)
	if err != nil {
		return Thread{}, err
	}

	if cap.Status != StatusFailed {
		return Thread{}, fmt.Errorf("%w: retry requires failed, got %s", ErrIllegalTransition, cap.Status)
	}

	if err := s.transition(ctx, id, StatusQueued, nil, kindNormal); err != nil {
		return Thread{}, err
	}

	if err := s.EnqueueAgent(ctx, id, "retry"); err != nil {
		return Thread{}, err
	}

	return getThread(ctx, s.store, id)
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

	if err := s.store.UpdateThreadStatus(ctx, id, string(to), reason, resolved); err != nil {
		return err
	}

	return s.noteSummary(ctx, id)
}

func (s *Service) firstMessageReady(ctx context.Context, cap Thread) bool {
	if cap.Status == StatusAwaitingTranscript {
		return false
	}

	if cap.Status == StatusAwaitingAttachments {
		body, err := s.store.FirstUserMessageBody(ctx, cap.ID)
		if err != nil {
			return false
		}

		if strings.TrimSpace(body) == "" {
			return false
		}
	}

	return true
}

func (s *Service) noteSummary(ctx context.Context, id uuid.UUID) error {
	if !s.summaries || s.jobs == nil {
		return nil
	}

	cap, err := getThread(ctx, s.store, id)
	if err != nil {
		return err
	}

	if s.firstMessageReady(ctx, cap) && cap.SummaryStage == nil {
		if err := s.jobs.Insert(ctx, s.store, jobs.SummarizeThreadArgs{
			ThreadID: id,
			Stage:    "initial",
		}, jobs.SummarizeInsertOpts()); err != nil {
			return err
		}
	}

	if cap.SummaryJobID != nil {
		if err := s.jobs.Cancel(ctx, s.store, *cap.SummaryJobID); err != nil {
			return err
		}
	}

	jobID, err := s.jobs.InsertID(ctx, s.store, jobs.SummarizeThreadArgs{
		ThreadID: id,
		Stage:    "refined",
	}, jobs.SummarizeRefineInsertOpts(cap.UpdatedAt.Add(s.idleAfter())))
	if err != nil {
		return err
	}

	return s.store.SetThreadSummaryJobID(ctx, id, &jobID)
}

// EnqueueAgent inserts an agent job in the current transaction.
func (s *Service) EnqueueAgent(ctx context.Context, id uuid.UUID, trigger string) error {
	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	return s.jobs.Insert(ctx, s.store, jobs.AgentArgs{ThreadID: id, Trigger: trigger}, jobs.AgentInsertOpts())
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

func getThread(ctx context.Context, st *store.Store, id uuid.UUID) (Thread, error) {
	row, err := st.GetThread(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Thread{}, ErrNotFound
		}

		return Thread{}, err
	}

	return fromStore(row), nil
}

func getForUpdate(ctx context.Context, st *store.Store, id uuid.UUID) (Thread, error) {
	row, err := st.GetThreadForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Thread{}, ErrNotFound
		}

		return Thread{}, err
	}

	return fromStore(row), nil
}

func fromStore(cap store.Thread) Thread {
	return Thread{
		ID:               cap.ID,
		Source:           cap.Source,
		TranscriptSource: cap.TranscriptSource,
		CapturedAt:       cap.CapturedAt,
		CapturedTZ:       cap.CapturedTZ,
		Metadata:         cap.Metadata,
		Trust:            cap.Trust,
		ParentThreadID:   cap.ParentThreadID,
		Status:           Status(cap.Status),
		StatusReason:     cap.StatusReason,
		Summary:          cap.Summary,
		SummaryStage:     cap.SummaryStage,
		SummaryJobID:     cap.SummaryJobID,
		ResolvedAt:       cap.ResolvedAt,
		CreatedAt:        cap.CreatedAt,
		UpdatedAt:        cap.UpdatedAt,
	}
}
