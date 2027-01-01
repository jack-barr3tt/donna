// Package followups schedules threads for later and fires them.
package followups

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
	"github.com/jack-barr3tt/donna/shared/threads"
)

const (
	statusScheduled = "scheduled"
	statusFired     = "fired"
	statusCancelled = "cancelled"
)

var (
	// ErrNotFound is returned when the follow-up does not exist.
	ErrNotFound = errors.New("follow-up not found")
	// ErrInvalid is returned when a schedule or cancel request is not valid.
	ErrInvalid = errors.New("invalid follow-up")
	// ErrInvalidState is returned when a follow-up can no longer be cancelled.
	ErrInvalidState = errors.New("invalid follow-up state")
)

// Followup is one scheduled follow-up.
type Followup = store.Followup

// ScheduleInput is the data needed to schedule a follow-up.
type ScheduleInput struct {
	ParentThreadID uuid.UUID
	CallID         uuid.UUID
	At             string
	After          string
	Instruction    string
}

// Options configures limits and the clock used for schedule and fire.
type Options struct {
	MaxChainDepth int
	MaxDelay      time.Duration
	Now           func() time.Time
}

// Scheduler is the follow-up service the MCP server calls.
type Scheduler interface {
	Schedule(ctx context.Context, in ScheduleInput) (Followup, error)
}

// Service owns follow-up rows, the fire job and cancel.
type Service struct {
	store   *store.Store
	threads *threads.Service
	jobs    *jobs.Client
	depth   int
	delay   time.Duration
	now     func() time.Time
}

// New returns a follow-up service. jobsClient may be set later with SetJobs.
func New(pool *pgxpool.Pool, threadSvc *threads.Service, opt Options) *Service {
	now := opt.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	return &Service{
		store:   store.New(pool),
		threads: threadSvc,
		depth:   opt.MaxChainDepth,
		delay:   opt.MaxDelay,
		now:     now,
	}
}

// SetJobs attaches the River client used to enqueue fire jobs.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// Using returns a service that runs on st.
func (s *Service) Using(st *store.Store) *Service {
	c := *s
	c.store = st

	if c.threads != nil {
		c.threads = c.threads.Using(st)
	}

	return &c
}

func (s *Service) inTx(ctx context.Context, fn func(*Service) error) error {
	return s.store.InTx(ctx, func(st *store.Store) error {
		return fn(s.Using(st))
	})
}

// Schedule inserts a follow-up and a River job for run_at in one transaction.
func (s *Service) Schedule(ctx context.Context, in ScheduleInput) (Followup, error) {
	return store.InTx(ctx, s.store, func(st *store.Store) (Followup, error) {
		return s.Using(st).schedule(ctx, in)
	})
}

func (s *Service) schedule(ctx context.Context, in ScheduleInput) (Followup, error) {
	in.Instruction = strings.TrimSpace(in.Instruction)
	if in.ParentThreadID == uuid.Nil {
		return Followup{}, fmt.Errorf("%w: thread is required", ErrInvalid)
	}

	if in.CallID == uuid.Nil {
		return Followup{}, fmt.Errorf("%w: call is required", ErrInvalid)
	}

	if in.Instruction == "" {
		return Followup{}, fmt.Errorf("%w: instruction is required", ErrInvalid)
	}

	existing, err := s.store.GetFollowupByCallID(ctx, in.CallID)
	if err == nil {
		return existing, nil
	}

	if !errors.Is(err, store.ErrNotFound) {
		return Followup{}, err
	}

	parent, err := s.threads.Get(ctx, in.ParentThreadID)
	if err != nil {
		if errors.Is(err, threads.ErrNotFound) {
			return Followup{}, fmt.Errorf("%w: parent thread", ErrNotFound)
		}

		return Followup{}, err
	}

	runAt, err := s.runAt(parent, in.At, in.After)
	if err != nil {
		return Followup{}, err
	}

	depth, err := s.chainDepth(ctx, s.store, parent)
	if err != nil {
		return Followup{}, err
	}

	if s.depth > 0 && depth > s.depth {
		return Followup{}, fmt.Errorf("%w: chain depth %d exceeds max_chain_depth %d", ErrInvalid, depth, s.depth)
	}

	id := uuid.New()
	if err := s.store.InsertFollowup(ctx, store.FollowupInsert{
		ID:             id,
		ParentThreadID: parent.ID,
		CallID:         in.CallID,
		RunAt:          runAt,
		Instruction:    in.Instruction,
		ChainDepth:     depth,
	}); err != nil {
		return Followup{}, err
	}

	if s.jobs == nil {
		return Followup{}, fmt.Errorf("jobs client is not configured")
	}

	jobID, err := s.jobs.InsertID(ctx, s.store, jobs.FollowupArgs{FollowupID: id}, jobs.FollowupInsertOpts(runAt))
	if err != nil {
		return Followup{}, err
	}

	if err := s.store.SetFollowupJobID(ctx, id, jobID); err != nil {
		return Followup{}, err
	}

	return s.store.GetFollowup(ctx, id)
}

// Fire creates the follow-up thread and marks the row fired, once.
func (s *Service) Fire(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.fire(ctx, id)
	})
}

func (s *Service) fire(ctx context.Context, id uuid.UUID) error {
	item, err := s.store.GetFollowupForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}

		return err
	}

	if item.Status != statusScheduled {
		return nil
	}

	parent, err := s.threads.Get(ctx, item.ParentThreadID)
	if err != nil {
		return err
	}

	trust, err := s.effectiveTrust(ctx, parent)
	if err != nil {
		return err
	}

	now := s.now()

	cap, _, err := s.threads.Create(ctx, threads.CreateInput{
		Source:         "followup",
		Body:           item.Instruction,
		CapturedAt:     now,
		CapturedTZ:     parent.CapturedTZ,
		Trust:          trust,
		ParentThreadID: &parent.ID,
	})
	if err != nil {
		return err
	}

	return s.store.MarkFollowupFired(ctx, item.ID, cap.ID)
}

// Cancel marks a scheduled follow-up cancelled and cancels its River job.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.cancel(ctx, id)
	})
}

func (s *Service) cancel(ctx context.Context, id uuid.UUID) error {
	item, err := s.store.GetFollowupForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}

		return err
	}

	switch item.Status {
	case statusCancelled:
		return nil
	case statusFired:
		return fmt.Errorf("%w: follow-up already fired", ErrInvalidState)
	case statusScheduled:
	default:
		return fmt.Errorf("%w: follow-up is %s", ErrInvalidState, item.Status)
	}

	if item.JobID != nil && s.jobs != nil {
		if err := s.jobs.Cancel(ctx, s.store, *item.JobID); err != nil {
			return err
		}
	}

	return s.store.MarkFollowupCancelled(ctx, item.ID)
}

// Get returns one live follow-up.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Followup, error) {
	item, err := s.store.GetFollowup(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Followup{}, ErrNotFound
		}

		return Followup{}, err
	}

	return item, nil
}

// List returns live follow-ups, scheduled first by run_at.
// A limit of 0 or less returns every live follow-up.
func (s *Service) List(ctx context.Context, limit int, after *store.FollowupAfter) ([]Followup, error) {
	return s.store.ListFollowups(ctx, limit, after)
}

// Count returns how many live follow-ups exist.
func (s *Service) Count(ctx context.Context) (int, error) {
	return s.store.CountFollowups(ctx)
}

// ListByParent returns live follow-ups scheduled from a thread.
func (s *Service) ListByParent(ctx context.Context, parentID uuid.UUID) ([]Followup, error) {
	return s.store.ListFollowupsByParent(ctx, parentID)
}

func (s *Service) runAt(parent threads.Thread, at, after string) (time.Time, error) {
	at = strings.TrimSpace(at)
	after = strings.TrimSpace(after)

	if (at == "") == (after == "") {
		return time.Time{}, fmt.Errorf("%w: provide at or after", ErrInvalid)
	}

	now := s.now()

	var runAt time.Time

	if at != "" {
		parsed, err := parseAt(at, parent.CapturedTZ)
		if err != nil {
			return time.Time{}, err
		}

		runAt = parsed
	} else {
		parsed, err := addAfter(now, after, parent.CapturedTZ)
		if err != nil {
			return time.Time{}, err
		}

		runAt = parsed
	}

	if !runAt.After(now) {
		return time.Time{}, fmt.Errorf("%w: run_at must be in the future", ErrInvalid)
	}

	if s.delay > 0 && runAt.After(now.Add(s.delay)) {
		return time.Time{}, fmt.Errorf("%w: run_at is more than max_delay ahead", ErrInvalid)
	}

	return runAt.UTC(), nil
}

func (s *Service) chainDepth(ctx context.Context, st *store.Store, parent threads.Thread) (int, error) {
	if parent.Source != "followup" {
		return 1, nil
	}

	item, err := st.GetFollowupByThreadID(ctx, parent.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, fmt.Errorf("%w: parent follow-up", ErrNotFound)
		}

		return 0, err
	}

	return item.ChainDepth + 1, nil
}

func (s *Service) effectiveTrust(ctx context.Context, cap threads.Thread) (string, error) {
	tainted, err := s.threadTainted(ctx, cap)
	if err != nil {
		return "", err
	}

	if tainted {
		return "untrusted", nil
	}

	return "trusted", nil
}

func (s *Service) threadTainted(ctx context.Context, cap threads.Thread) (bool, error) {
	if cap.Trust == "untrusted" {
		return true, nil
	}

	messages, err := s.store.ListAgentMessages(ctx, cap.ID)
	if err != nil {
		return false, err
	}

	for _, message := range messages {
		if message.Tainted {
			return true, nil
		}
	}

	if cap.ParentThreadID == nil {
		return false, nil
	}

	parent, err := s.threads.Get(ctx, *cap.ParentThreadID)
	if err != nil {
		return false, err
	}

	return s.threadTainted(ctx, parent)
}
