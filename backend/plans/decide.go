package plans

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/jobs"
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
	cap, err := lockCapture(ctx, tx, captureID)
	if err != nil {
		return err
	}

	if cap.Status == captures.StatusExecuting {
		return fmt.Errorf("%w: dismiss refused while executing", captures.ErrIllegalTransition)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE tool_calls
		SET status = $2, updated_at = now()
		WHERE capture_id = $1 AND status IN ($3, $4) AND deleted_at IS NULL
	`, captureID, callCancelled, callProposed, callApproved); err != nil {
		return fmt.Errorf("cancel tool calls: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE plans
		SET status = $2, updated_at = now()
		WHERE capture_id = $1 AND status = $3 AND deleted_at IS NULL
	`, captureID, planCancelled, planAwaiting); err != nil {
		return fmt.Errorf("cancel plans: %w", err)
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

	peek, err := getCall(ctx, tx, callID)
	if err != nil {
		return err
	}

	cap, err := lockCapture(ctx, tx, peek.CaptureID)
	if err != nil {
		return err
	}

	plan, err := lockPlan(ctx, tx, peek.PlanID)
	if err != nil {
		return err
	}

	call, err := lockCall(ctx, tx, callID)
	if err != nil {
		return err
	}

	if call.Status != callProposed || plan.Status != planAwaiting || cap.Status != captures.StatusAwaitingApproval {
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

	if _, err := tx.Exec(ctx, `
		UPDATE tool_calls
		SET status = $2, decided_by = $3, reject_reason = $4, decided_at = $5, updated_at = now()
		WHERE id = $1
	`, callID, status, decidedByUser, rejectReason, now); err != nil {
		return fmt.Errorf("store call decision: %w", err)
	}

	return s.startIfDecided(ctx, tx, plan.ID, cap.ID)
}

func (s *Service) startIfDecided(ctx context.Context, tx pgx.Tx, planID, captureID uuid.UUID) error {
	var proposed, approved int
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE status = $2),
			count(*) FILTER (WHERE status = $3)
		FROM tool_calls
		WHERE plan_id = $1 AND deleted_at IS NULL
	`, planID, callProposed, callApproved).Scan(&proposed, &approved); err != nil {
		return fmt.Errorf("count plan decisions: %w", err)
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

	if _, err := tx.Exec(ctx, `
		UPDATE plans SET status = $2, updated_at = now() WHERE id = $1
	`, planID, planExecuting); err != nil {
		return fmt.Errorf("mark plan executing: %w", err)
	}

	if err := s.captures.TransitionTx(ctx, tx, captureID, captures.StatusExecuting, nil); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT id FROM tool_calls
		WHERE plan_id = $1 AND status = $2 AND deleted_at IS NULL
		ORDER BY position ASC
	`, planID, callApproved)
	if err != nil {
		return fmt.Errorf("list approved calls: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("scan approved call: %w", err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("list approved calls: %w", err)
	}

	for _, id := range ids {
		if err := s.jobs.InsertTx(ctx, tx, jobs.ExecuteCallArgs{CallID: id}, jobs.ExecuteInsertOpts()); err != nil {
			return err
		}
	}

	return nil
}

func getCall(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Call, error) {
	var call Call

	err := tx.QueryRow(ctx, `
		SELECT id, plan_id, capture_id, position, server, tool, arguments, summary, status,
		       decided_by, reject_reason, result, error, decided_at, executed_at, created_at, updated_at
		FROM tool_calls
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(
		&call.ID, &call.PlanID, &call.CaptureID, &call.Position, &call.Server, &call.Tool,
		&call.Arguments, &call.Summary, &call.Status, &call.DecidedBy, &call.RejectReason,
		&call.Result, &call.Error, &call.DecidedAt, &call.ExecutedAt, &call.CreatedAt, &call.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Call{}, ErrCallNotFound
	}

	if err != nil {
		return Call{}, fmt.Errorf("get tool call: %w", err)
	}

	return call, nil
}

func lockCall(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Call, error) {
	var call Call

	err := tx.QueryRow(ctx, `
		SELECT id, plan_id, capture_id, position, server, tool, arguments, summary, status,
		       decided_by, reject_reason, result, error, decided_at, executed_at, created_at, updated_at
		FROM tool_calls
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id).Scan(
		&call.ID, &call.PlanID, &call.CaptureID, &call.Position, &call.Server, &call.Tool,
		&call.Arguments, &call.Summary, &call.Status, &call.DecidedBy, &call.RejectReason,
		&call.Result, &call.Error, &call.DecidedAt, &call.ExecutedAt, &call.CreatedAt, &call.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Call{}, ErrCallNotFound
	}

	if err != nil {
		return Call{}, fmt.Errorf("lock tool call: %w", err)
	}

	return call, nil
}

func lockPlan(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Plan, error) {
	var plan Plan

	err := tx.QueryRow(ctx, `
		SELECT id, run_id, capture_id, summary, status, created_at, updated_at
		FROM plans
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id).Scan(&plan.ID, &plan.RunID, &plan.CaptureID, &plan.Summary, &plan.Status, &plan.CreatedAt, &plan.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, fmt.Errorf("%w: plan", ErrCallNotFound)
	}

	if err != nil {
		return Plan{}, fmt.Errorf("lock plan: %w", err)
	}

	return plan, nil
}

type lockedCapture struct {
	ID     uuid.UUID
	Status captures.Status
	Trust  string
	Body   string
}

func lockCapture(ctx context.Context, tx pgx.Tx, id uuid.UUID) (lockedCapture, error) {
	var (
		cap    lockedCapture
		status string
	)

	err := tx.QueryRow(ctx, `
		SELECT id, status, trust, body FROM captures
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id).Scan(&cap.ID, &status, &cap.Trust, &cap.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedCapture{}, captures.ErrNotFound
	}

	if err != nil {
		return lockedCapture{}, fmt.Errorf("lock capture: %w", err)
	}

	cap.Status = captures.Status(status)

	return cap, nil
}
