package plans

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/tools"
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

	status, result, execErr := s.invoke(ctx, call)

	return s.settleCall(ctx, call, status, result, execErr)
}

func (s *Service) beginExecute(ctx context.Context, callID uuid.UUID) (bool, Call, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, Call{}, fmt.Errorf("begin execute: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	peek, err := getCall(ctx, tx, callID)
	if err != nil {
		if errors.Is(err, ErrCallNotFound) {
			return false, Call{}, nil
		}

		return false, Call{}, err
	}

	if _, err := lockCapture(ctx, tx, peek.CaptureID); err != nil {
		return false, Call{}, err
	}

	if _, err := lockPlan(ctx, tx, peek.PlanID); err != nil {
		return false, Call{}, err
	}

	call, err := lockCall(ctx, tx, callID)
	if err != nil {
		return false, Call{}, err
	}

	switch call.Status {
	case callExecuting:
		msg := unknownCrash
		if err := storeCallOutcome(ctx, tx, call.ID, callUnknown, nil, &msg); err != nil {
			return false, Call{}, err
		}

		if err := s.settlePlanTx(ctx, tx, call.PlanID, call.CaptureID); err != nil {
			return false, Call{}, err
		}

		if err := tx.Commit(ctx); err != nil {
			return false, Call{}, fmt.Errorf("commit unknown call: %w", err)
		}

		return false, call, nil
	case callApproved:
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `
			UPDATE tool_calls
			SET status = $2, executed_at = $3, updated_at = now()
			WHERE id = $1
		`, call.ID, callExecuting, now); err != nil {
			return false, Call{}, fmt.Errorf("mark call executing: %w", err)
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

func (s *Service) invoke(ctx context.Context, call Call) (string, *string, *string) {
	if s.executor == nil {
		msg := "no tool executor is configured"

		return callFailed, nil, &msg
	}

	trust := tools.TrustTrusted

	tainted, err := s.EffectiveTaint(ctx, call.CaptureID)
	if err != nil {
		msg := err.Error()
		return callFailed, nil, &msg
	}

	if tainted {
		trust = tools.TrustUntrusted
	}

	cap, err := s.captures.Get(ctx, call.CaptureID)
	if err != nil {
		msg := err.Error()
		return callFailed, nil, &msg
	}

	res, err := s.executor.Call(ctx, tools.Call{
		Server:    call.Server,
		Tool:      call.Tool,
		Arguments: call.Arguments,
		Context: tools.CallContext{
			CaptureID: call.CaptureID.String(),
			CallID:    call.ID.String(),
			Approved:  true,
			Trust:     trust,
			URLs:      urlPattern.FindAllString(cap.Body, -1),
		},
	})
	if err != nil {
		var callErr *tools.CallError
		if errors.As(err, &callErr) {
			msg := callErr.Error()
			if callErr.Kind == tools.FailureUnknown {
				return callUnknown, nil, &msg
			}

			return callFailed, nil, &msg
		}

		msg := err.Error()

		return callFailed, nil, &msg
	}

	text := res.Text
	if res.IsError {
		return callFailed, nil, &text
	}

	return callDone, &text, nil
}

func (s *Service) settleCall(ctx context.Context, call Call, status string, result, execErr *string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin settle call: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := lockCapture(ctx, tx, call.CaptureID); err != nil {
		return err
	}

	if _, err := lockPlan(ctx, tx, call.PlanID); err != nil {
		return err
	}

	current, err := lockCall(ctx, tx, call.ID)
	if err != nil {
		return err
	}

	if current.Status != callExecuting {
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit already settled: %w", err)
		}

		return nil
	}

	if err := storeCallOutcome(ctx, tx, current.ID, status, result, execErr); err != nil {
		return err
	}

	if err := s.settlePlanTx(ctx, tx, current.PlanID, current.CaptureID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit settle call: %w", err)
	}

	return nil
}

func (s *Service) settlePlanTx(ctx context.Context, tx pgx.Tx, planID, captureID uuid.UUID) error {
	var pending int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM tool_calls
		WHERE plan_id = $1 AND deleted_at IS NULL
		  AND status NOT IN ($2, $3, $4, $5, $6)
	`, planID, callRejected, callCancelled, callDone, callFailed, callUnknown).Scan(&pending); err != nil {
		return fmt.Errorf("count unsettled calls: %w", err)
	}

	if pending > 0 {
		return nil
	}

	return s.finishPlanTx(ctx, tx, planID, captureID, planExecuting)
}

func (s *Service) finishPlanTx(ctx context.Context, tx pgx.Tx, planID, captureID uuid.UUID, from string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE plans SET status = $2, updated_at = now()
		WHERE id = $1 AND status = $3 AND deleted_at IS NULL
	`, planID, planFinished, from)
	if err != nil {
		return fmt.Errorf("finish plan: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return nil
	}

	if err := s.captures.TransitionTx(ctx, tx, captureID, captures.StatusQueued, nil); err != nil {
		return err
	}

	return s.captures.EnqueueAgentTx(ctx, tx, captureID, triggerPlanFinished)
}

func storeCallOutcome(ctx context.Context, tx pgx.Tx, id uuid.UUID, status string, result, execErr *string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE tool_calls
		SET status = $2, result = $3, error = $4, updated_at = now()
		WHERE id = $1
	`, id, status, result, execErr); err != nil {
		return fmt.Errorf("store call outcome: %w", err)
	}

	return nil
}
