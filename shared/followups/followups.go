// Package followups schedules captures for later and fires them (spec §8.9).
package followups

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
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
	ParentCaptureID uuid.UUID
	CallID          uuid.UUID
	At              string
	After           string
	Instruction     string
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
	store    *store.Store
	captures *captures.Service
	jobs     *jobs.Client
	depth    int
	delay    time.Duration
	now      func() time.Time
}

// New returns a follow-up service. jobsClient may be set later with SetJobs.
func New(pool *pgxpool.Pool, capSvc *captures.Service, opt Options) *Service {
	now := opt.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	return &Service{
		store:    store.New(pool),
		captures: capSvc,
		depth:    opt.MaxChainDepth,
		delay:    opt.MaxDelay,
		now:      now,
	}
}

// SetJobs attaches the River client used to enqueue fire jobs.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// Schedule inserts a follow-up and a River job for run_at in one transaction.
func (s *Service) Schedule(ctx context.Context, in ScheduleInput) (Followup, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return Followup{}, fmt.Errorf("begin schedule: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	item, err := s.ScheduleTx(ctx, tx, in)
	if err != nil {
		return Followup{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Followup{}, fmt.Errorf("commit schedule: %w", err)
	}

	return item, nil
}

// ScheduleTx inserts a follow-up and its fire job on tx.
func (s *Service) ScheduleTx(ctx context.Context, tx pgx.Tx, in ScheduleInput) (Followup, error) {
	st := s.store.Using(tx)

	in.Instruction = strings.TrimSpace(in.Instruction)
	if in.ParentCaptureID == uuid.Nil {
		return Followup{}, fmt.Errorf("%w: capture is required", ErrInvalid)
	}

	if in.CallID == uuid.Nil {
		return Followup{}, fmt.Errorf("%w: call is required", ErrInvalid)
	}

	if in.Instruction == "" {
		return Followup{}, fmt.Errorf("%w: instruction is required", ErrInvalid)
	}

	existing, err := st.GetFollowupByCallID(ctx, in.CallID)
	if err == nil {
		return existing, nil
	}

	if !errors.Is(err, store.ErrNotFound) {
		return Followup{}, err
	}

	parent, err := s.captures.Get(ctx, in.ParentCaptureID)
	if err != nil {
		if errors.Is(err, captures.ErrNotFound) {
			return Followup{}, fmt.Errorf("%w: parent capture", ErrNotFound)
		}

		return Followup{}, err
	}

	runAt, err := s.runAt(parent, in.At, in.After)
	if err != nil {
		return Followup{}, err
	}

	depth, err := s.chainDepth(ctx, st, parent)
	if err != nil {
		return Followup{}, err
	}

	if s.depth > 0 && depth > s.depth {
		return Followup{}, fmt.Errorf("%w: chain depth %d exceeds max_chain_depth %d", ErrInvalid, depth, s.depth)
	}

	id := uuid.New()
	if err := st.InsertFollowup(ctx, store.FollowupInsert{
		ID:              id,
		ParentCaptureID: parent.ID,
		CallID:          in.CallID,
		RunAt:           runAt,
		Instruction:     in.Instruction,
		ChainDepth:      depth,
	}); err != nil {
		return Followup{}, err
	}

	if s.jobs == nil {
		return Followup{}, fmt.Errorf("jobs client is not configured")
	}

	jobID, err := s.jobs.InsertTxID(ctx, tx, jobs.FollowupArgs{FollowupID: id}, jobs.FollowupInsertOpts(runAt))
	if err != nil {
		return Followup{}, err
	}

	if err := st.SetFollowupJobID(ctx, id, jobID); err != nil {
		return Followup{}, err
	}

	return st.GetFollowup(ctx, id)
}

// Fire creates the follow-up capture and marks the row fired, once.
func (s *Service) Fire(ctx context.Context, id uuid.UUID) error {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin fire: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.FireTx(ctx, tx, id); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit fire: %w", err)
	}

	return nil
}

// FireTx creates the follow-up capture on tx and marks the row fired.
func (s *Service) FireTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	st := s.store.Using(tx)

	item, err := st.GetFollowupForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}

		return err
	}

	if item.Status != statusScheduled {
		return nil
	}

	parent, err := s.captures.Get(ctx, item.ParentCaptureID)
	if err != nil {
		return err
	}

	trust, err := s.effectiveTrust(ctx, parent)
	if err != nil {
		return err
	}

	now := s.now()

	cap, _, err := s.captures.CreateTx(ctx, tx, captures.CreateInput{
		Source:          "followup",
		Body:            item.Instruction,
		CapturedAt:      now,
		CapturedTZ:      parent.CapturedTZ,
		Trust:           trust,
		ParentCaptureID: &parent.ID,
	})
	if err != nil {
		return err
	}

	return st.MarkFollowupFired(ctx, item.ID, cap.ID)
}

// Cancel marks a scheduled follow-up cancelled and cancels its River job.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) error {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin cancel: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.CancelTx(ctx, tx, id); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit cancel: %w", err)
	}

	return nil
}

// CancelTx cancels a scheduled follow-up on tx.
func (s *Service) CancelTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	st := s.store.Using(tx)

	item, err := st.GetFollowupForUpdate(ctx, id)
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
		if err := s.jobs.CancelTx(ctx, tx, *item.JobID); err != nil {
			return err
		}
	}

	return st.MarkFollowupCancelled(ctx, item.ID)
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
func (s *Service) List(ctx context.Context) ([]Followup, error) {
	return s.store.ListFollowups(ctx)
}

// ListByParent returns live follow-ups scheduled from a capture.
func (s *Service) ListByParent(ctx context.Context, parentID uuid.UUID) ([]Followup, error) {
	return s.store.ListFollowupsByParent(ctx, parentID)
}

func (s *Service) runAt(parent captures.Capture, at, after string) (time.Time, error) {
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

func (s *Service) chainDepth(ctx context.Context, st *store.Store, parent captures.Capture) (int, error) {
	if parent.Source != "followup" {
		return 1, nil
	}

	item, err := st.GetFollowupByCaptureID(ctx, parent.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, fmt.Errorf("%w: parent follow-up", ErrNotFound)
		}

		return 0, err
	}

	return item.ChainDepth + 1, nil
}

func (s *Service) effectiveTrust(ctx context.Context, cap captures.Capture) (string, error) {
	tainted, err := s.captureTainted(ctx, cap)
	if err != nil {
		return "", err
	}

	if tainted {
		return "untrusted", nil
	}

	return "trusted", nil
}

func (s *Service) captureTainted(ctx context.Context, cap captures.Capture) (bool, error) {
	if cap.Trust == "untrusted" {
		return true, nil
	}

	runs, err := s.store.ListAgentRuns(ctx, cap.ID)
	if err != nil {
		return false, err
	}

	for _, run := range runs {
		if run.Tainted {
			return true, nil
		}
	}

	if cap.ParentCaptureID == nil {
		return false, nil
	}

	parent, err := s.captures.Get(ctx, *cap.ParentCaptureID)
	if err != nil {
		return false, err
	}

	return s.captureTainted(ctx, parent)
}
