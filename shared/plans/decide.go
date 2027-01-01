package plans

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

var (
	// ErrCallNotFound is returned when the tool call does not exist.
	ErrCallNotFound = errors.New("tool call not found")
	// ErrInvalidState is returned when a call cannot be decided.
	ErrInvalidState = errors.New("invalid call state")
	// ErrInvalid is returned for a malformed decision.
	ErrInvalid = errors.New("invalid decision")
)

// Approve marks a proposed call approved. The last decision starts execution
// or, if every call was rejected, the next turn.
func (s *Service) Approve(ctx context.Context, callID uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.decide(ctx, callID, true, "")
	})
}

// Reject marks a proposed call rejected with an optional reason.
func (s *Service) Reject(ctx context.Context, callID uuid.UUID, reason string) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.decide(ctx, callID, false, reason)
	})
}

// Send cancels undecided calls and awaiting plans, supersedes open questions,
// stores a later user message, and queues the thread for another agent turn.
// Execution in progress is refused.
func (s *Service) Send(ctx context.Context, threadID uuid.UUID, body string, attachments []threads.Attachment) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.send(ctx, threadID, body, attachments)
	})
}

func (s *Service) send(ctx context.Context, threadID uuid.UUID, body string, attachments []threads.Attachment) error {
	thread, err := lockThread(ctx, s.db, threadID)
	if err != nil {
		return err
	}

	switch thread.Status {
	case threads.StatusQueued, threads.StatusThinking, threads.StatusExecuting:
		return fmt.Errorf("%w: send refused while %s", threads.ErrIllegalTransition, thread.Status)
	}

	if err := s.db.CancelOpenToolCalls(ctx, threadID); err != nil {
		return err
	}

	if err := s.db.CancelAwaitingPlans(ctx, threadID); err != nil {
		return err
	}

	if s.questions != nil {
		if err := s.questions.SupersedeOpen(ctx, threadID); err != nil {
			return err
		}
	}

	return s.threads.Send(ctx, threadID, body, attachments)
}

// Dismiss cancels undecided calls and dismisses the thread. Execution in
// progress is refused.
func (s *Service) Dismiss(ctx context.Context, threadID uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.dismiss(ctx, threadID)
	})
}

func (s *Service) dismiss(ctx context.Context, threadID uuid.UUID) error {
	cap, err := lockThread(ctx, s.db, threadID)
	if err != nil {
		return err
	}

	if cap.Status == threads.StatusExecuting {
		return fmt.Errorf("%w: dismiss refused while executing", threads.ErrIllegalTransition)
	}

	if err := s.db.CancelOpenToolCalls(ctx, threadID); err != nil {
		return err
	}

	if err := s.db.CancelAwaitingPlans(ctx, threadID); err != nil {
		return err
	}

	if s.questions != nil {
		if err := s.questions.SupersedeOpen(ctx, threadID); err != nil {
			return err
		}
	}

	return s.threads.Dismiss(ctx, threadID)
}

func (s *Service) decide(ctx context.Context, callID uuid.UUID, approve bool, reason string) error {
	if callID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalid)
	}

	peek, err := getCall(ctx, s.db, callID)
	if err != nil {
		return err
	}

	cap, err := lockThread(ctx, s.db, peek.ThreadID)
	if err != nil {
		return err
	}

	plan, err := lockPlan(ctx, s.db, peek.PlanID)
	if err != nil {
		return err
	}

	call, err := lockCall(ctx, s.db, callID)
	if err != nil {
		return err
	}

	if plan.Status != planAwaiting || cap.Status != threads.StatusAwaitingApproval {
		return ErrInvalidState
	}

	if approve {
		if call.Status != callProposed {
			return ErrInvalidState
		}
	} else if call.Status != callProposed && !ruleApproved(call) {
		return ErrInvalidState
	}

	now := time.Now().UTC()
	status := callRejected

	var rejectReason any

	if approve {
		status = callApproved
	} else if trimmed := strings.TrimSpace(reason); trimmed != "" {
		rejectReason = trimmed
	}

	if err := s.db.StoreCallDecision(ctx, callID, status, decidedByUser, rejectReason, now); err != nil {
		return err
	}

	return s.startIfDecided(ctx, plan.ID, cap.ID)
}

func (s *Service) startIfDecided(ctx context.Context, planID, threadID uuid.UUID) error {
	proposed, approved, err := s.db.CountPlanDecisions(ctx, planID)
	if err != nil {
		return err
	}

	if proposed > 0 {
		return nil
	}

	if approved == 0 {
		return s.finishPlan(ctx, planID, threadID, planAwaiting)
	}

	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	if err := s.db.UpdatePlanStatus(ctx, planID, planExecuting); err != nil {
		return err
	}

	if err := s.threads.Transition(ctx, threadID, threads.StatusExecuting, nil); err != nil {
		return err
	}

	ids, err := s.db.ListApprovedCallIDs(ctx, planID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := s.jobs.Insert(ctx, s.db, jobs.ExecuteCallArgs{CallID: id}, jobs.ExecuteInsertOpts()); err != nil {
			return err
		}
	}

	return nil
}

func ruleApproved(call Call) bool {
	return call.Status == callApproved && call.DecidedBy != nil && *call.DecidedBy == decidedByRule
}

func getCall(ctx context.Context, st *store.Store, id uuid.UUID) (Call, error) {
	call, err := st.GetToolCall(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Call{}, ErrCallNotFound
	}

	if err != nil {
		return Call{}, err
	}

	return call, nil
}

func lockCall(ctx context.Context, st *store.Store, id uuid.UUID) (Call, error) {
	call, err := st.GetToolCallForUpdate(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Call{}, ErrCallNotFound
	}

	if err != nil {
		return Call{}, err
	}

	return call, nil
}

func lockPlan(ctx context.Context, st *store.Store, id uuid.UUID) (Plan, error) {
	plan, err := st.GetPlanForUpdate(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Plan{}, fmt.Errorf("%w: plan", ErrCallNotFound)
	}

	if err != nil {
		return Plan{}, err
	}

	return fromStorePlan(plan), nil
}

type lockedThread struct {
	ID     uuid.UUID
	Status threads.Status
	Trust  string
}

func lockThread(ctx context.Context, st *store.Store, id uuid.UUID) (lockedThread, error) {
	row, err := st.GetThreadForUpdate(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return lockedThread{}, threads.ErrNotFound
	}

	if err != nil {
		return lockedThread{}, err
	}

	return lockedThread{
		ID:     row.ID,
		Status: threads.Status(row.Status),
		Trust:  row.Trust,
	}, nil
}
