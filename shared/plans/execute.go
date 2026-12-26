package plans

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/tools"
)

var urlPattern = regexp.MustCompile(`https?://[^\s]+`)

const unknownCrash = "outcome unknown after a crash; the call may already have taken effect"

// ExecuteCall runs one approved call. A job that finds the call already
// executing marks it unknown and does not send the tool again.
func (s *Service) ExecuteCall(ctx context.Context, callID uuid.UUID) error {
	started, call, err := s.beginExecute(ctx, callID)
	if err != nil {
		return err
	}

	if !started {
		return nil
	}

	status, result, execErr, untrusted := s.invoke(ctx, call)

	return s.settleCall(ctx, call, status, result, execErr, untrusted)
}

func (s *Service) beginExecute(ctx context.Context, callID uuid.UUID) (bool, Call, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, Call{}, fmt.Errorf("begin execute: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.db.Using(tx)

	peek, err := getCall(ctx, st, callID)
	if err != nil {
		if errors.Is(err, ErrCallNotFound) {
			return false, Call{}, nil
		}

		return false, Call{}, err
	}

	if _, err := lockCapture(ctx, st, peek.CaptureID); err != nil {
		return false, Call{}, err
	}

	planID, err := callPlanID(peek)
	if err != nil {
		return false, Call{}, err
	}

	if _, err := lockPlan(ctx, st, planID); err != nil {
		return false, Call{}, err
	}

	call, err := lockCall(ctx, st, callID)
	if err != nil {
		return false, Call{}, err
	}

	switch call.Status {
	case callExecuting:
		msg := unknownCrash
		if err := storeCallOutcome(ctx, st, call.ID, callUnknown, nil, &msg); err != nil {
			return false, Call{}, err
		}

		if err := s.settlePlanTx(ctx, tx, planID, call.CaptureID); err != nil {
			return false, Call{}, err
		}

		if err := tx.Commit(ctx); err != nil {
			return false, Call{}, fmt.Errorf("commit unknown call: %w", err)
		}

		return false, call, nil
	case callApproved:
		now := time.Now().UTC()
		if err := st.MarkCallExecuting(ctx, call.ID, now); err != nil {
			return false, Call{}, err
		}

		if err := tx.Commit(ctx); err != nil {
			return false, Call{}, fmt.Errorf("commit executing: %w", err)
		}

		call.Status = callExecuting

		return true, call, nil
	default:
		if err := tx.Commit(ctx); err != nil {
			return false, Call{}, fmt.Errorf("commit skipped call: %w", err)
		}

		return false, call, nil
	}
}

func (s *Service) invoke(ctx context.Context, call Call) (string, *string, *string, bool) {
	if s.executor == nil {
		msg := "no tool executor is configured"

		return callFailed, nil, &msg, false
	}

	trust := tools.TrustTrusted

	tainted, err := s.EffectiveTaint(ctx, call.CaptureID)
	if err != nil {
		msg := err.Error()
		return callFailed, nil, &msg, false
	}

	if tainted {
		trust = tools.TrustUntrusted
	}

	cap, err := s.captures.Get(ctx, call.CaptureID)
	if err != nil {
		msg := err.Error()
		return callFailed, nil, &msg, false
	}

	res, err := s.executor.Call(ctx, tools.Call{
		Server:    call.Server,
		Tool:      call.Tool,
		Arguments: call.Arguments,
		Context: tools.CallContext{
			CaptureID: call.CaptureID.String(),
			CallID:    call.ID.String(),
			Approved:  call.DecidedBy == nil || *call.DecidedBy != decidedByRule,
			Trust:     trust,
			URLs:      urlPattern.FindAllString(cap.Body, -1),
		},
	})

	untrusted := res.Trust == tools.TrustUntrusted

	if err != nil {
		var callErr *tools.CallError
		if errors.As(err, &callErr) {
			msg := callErr.Error()
			if callErr.Kind == tools.FailureUnknown {
				return callUnknown, nil, &msg, untrusted
			}

			return callFailed, nil, &msg, untrusted
		}

		msg := err.Error()

		return callFailed, nil, &msg, untrusted
	}

	text := res.Text
	if res.IsError {
		return callFailed, nil, &text, untrusted
	}

	return callDone, &text, nil, untrusted
}

func (s *Service) settleCall(ctx context.Context, call Call, status string, result, execErr *string, untrusted bool) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin settle call: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.db.Using(tx)
	if _, err := lockCapture(ctx, st, call.CaptureID); err != nil {
		return err
	}

	planID, err := callPlanID(call)
	if err != nil {
		return err
	}

	if _, err := lockPlan(ctx, st, planID); err != nil {
		return err
	}

	current, err := lockCall(ctx, st, call.ID)
	if err != nil {
		return err
	}

	if current.Status != callExecuting {
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit already settled: %w", err)
		}

		return nil
	}

	if err := storeCallOutcome(ctx, st, current.ID, status, result, execErr); err != nil {
		return err
	}

	if untrusted {
		if err := st.MarkRunTainted(ctx, current.RunID); err != nil {
			return err
		}
	}

	if err := s.settlePlanTx(ctx, tx, planID, current.CaptureID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit settle call: %w", err)
	}

	return nil
}

func (s *Service) settlePlanTx(ctx context.Context, tx pgx.Tx, planID, captureID uuid.UUID) error {
	pending, err := s.db.Using(tx).CountUnsettledCalls(ctx, planID)
	if err != nil {
		return err
	}

	if pending > 0 {
		return nil
	}

	return s.finishPlanTx(ctx, tx, planID, captureID, planExecuting)
}

func (s *Service) finishPlanTx(ctx context.Context, tx pgx.Tx, planID, captureID uuid.UUID, from string) error {
	n, err := s.db.Using(tx).FinishPlan(ctx, planID, from)
	if err != nil {
		return err
	}

	if n == 0 {
		return nil
	}

	if err := s.captures.TransitionTx(ctx, tx, captureID, captures.StatusQueued, nil); err != nil {
		return err
	}

	return s.captures.EnqueueAgentTx(ctx, tx, captureID, triggerPlanFinished)
}

func storeCallOutcome(ctx context.Context, st *store.Store, id uuid.UUID, status string, result, execErr *string) error {
	return st.StoreCallOutcome(ctx, id, status, result, execErr)
}
