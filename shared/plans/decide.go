package plans

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
)

var (
	// ErrCallNotFound is returned when the tool call does not exist.
	ErrCallNotFound = errors.New("tool call not found")
	// ErrInvalidState is returned when a call cannot be decided.
	ErrInvalidState = errors.New("invalid call state")
	// ErrInvalid is returned for a malformed decision.
	ErrInvalid = errors.New("invalid decision")
)

// ApproveTx marks a proposed call approved. The last decision starts execution
// or, if every call was rejected, the next round.
func (s *Service) ApproveTx(ctx context.Context, tx pgx.Tx, callID uuid.UUID) error {
	return s.decideTx(ctx, tx, callID, true, "")
}

// RejectTx marks a proposed call rejected with an optional reason.
func (s *Service) RejectTx(ctx context.Context, tx pgx.Tx, callID uuid.UUID, reason string) error {
	return s.decideTx(ctx, tx, callID, false, reason)
}

// DismissTx cancels undecided calls and dismisses the capture. Execution in
// progress is refused.
func (s *Service) DismissTx(ctx context.Context, tx pgx.Tx, captureID uuid.UUID) error {
	st := s.db.Using(tx)

	cap, err := lockCapture(ctx, st, captureID)
	if err != nil {
		return err
	}

	if cap.Status == captures.StatusExecuting {
		return fmt.Errorf("%w: dismiss refused while executing", captures.ErrIllegalTransition)
	}

	if err := st.CancelOpenToolCalls(ctx, captureID); err != nil {
		return err
	}

	if err := st.CancelAwaitingPlans(ctx, captureID); err != nil {
		return err
	}

	if s.clarifications != nil {
		if err := s.clarifications.SupersedeOpenTx(ctx, tx, captureID); err != nil {
			return err
		}
	}

	return s.captures.DismissTx(ctx, tx, captureID)
}

func (s *Service) decideTx(ctx context.Context, tx pgx.Tx, callID uuid.UUID, approve bool, reason string) error {
	if callID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalid)
	}

	st := s.db.Using(tx)

	peek, err := getCall(ctx, st, callID)
	if err != nil {
		return err
	}

	cap, err := lockCapture(ctx, st, peek.CaptureID)
	if err != nil {
		return err
	}

	planID, err := callPlanID(peek)
	if err != nil {
		return err
	}

	plan, err := lockPlan(ctx, st, planID)
	if err != nil {
		return err
	}

	call, err := lockCall(ctx, st, callID)
	if err != nil {
		return err
	}

	if plan.Status != planAwaiting || cap.Status != captures.StatusAwaitingApproval {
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

	if err := st.StoreCallDecision(ctx, callID, status, decidedByUser, rejectReason, now); err != nil {
		return err
	}

	return s.startIfDecided(ctx, tx, plan.ID, cap.ID)
}

func (s *Service) startIfDecided(ctx context.Context, tx pgx.Tx, planID, captureID uuid.UUID) error {
	st := s.db.Using(tx)

	proposed, approved, err := st.CountPlanDecisions(ctx, planID)
	if err != nil {
		return err
	}

	if proposed > 0 {
		return nil
	}

	if approved == 0 {
		return s.finishPlanTx(ctx, tx, planID, captureID, planAwaiting)
	}

	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	if err := st.UpdatePlanStatus(ctx, planID, planExecuting); err != nil {
		return err
	}

	if err := s.captures.TransitionTx(ctx, tx, captureID, captures.StatusExecuting, nil); err != nil {
		return err
	}

	ids, err := st.ListApprovedCallIDs(ctx, planID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := s.jobs.InsertTx(ctx, tx, jobs.ExecuteCallArgs{CallID: id}, jobs.ExecuteInsertOpts()); err != nil {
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

func callPlanID(call Call) (uuid.UUID, error) {
	if call.PlanID == nil {
		return uuid.Nil, ErrInvalidState
	}

	return *call.PlanID, nil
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

type lockedCapture struct {
	ID     uuid.UUID
	Status captures.Status
	Trust  string
	Body   string
}

func lockCapture(ctx context.Context, st *store.Store, id uuid.UUID) (lockedCapture, error) {
	row, err := st.GetCaptureForUpdate(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return lockedCapture{}, captures.ErrNotFound
	}

	if err != nil {
		return lockedCapture{}, err
	}

	return lockedCapture{
		ID:     row.ID,
		Status: captures.Status(row.Status),
		Trust:  row.Trust,
		Body:   row.Body,
	}, nil
}
