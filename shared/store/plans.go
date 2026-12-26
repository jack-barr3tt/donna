package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AgentRun is one stored agent round. Internal job and thread fields stay here.
type AgentRun struct {
	ID               uuid.UUID
	CaptureID        uuid.UUID
	Round            int
	Trigger          string
	UndoCallID       *uuid.UUID
	Model            string
	PromptName       string
	PromptVersion    string
	Tainted          bool
	RawOutput        string
	Outcome          string
	Summary          string
	ValidationErrors json.RawMessage
	LatencyMS        int
	CreatedAt        time.Time
	Seq              int64
	DeletedAt        *time.Time
}

// Plan is one stored plan row.
type Plan struct {
	ID        uuid.UUID
	RunID     uuid.UUID
	CaptureID uuid.UUID
	Summary   string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
	Seq       int64
	DeletedAt *time.Time
}

// ToolCall is one stored tool call.
type ToolCall struct {
	ID           uuid.UUID
	RunID        uuid.UUID
	PlanID       *uuid.UUID
	CaptureID    uuid.UUID
	Position     int
	Server       string
	Tool         string
	Arguments    json.RawMessage
	Summary      string
	Status       string
	DecidedBy    *string
	RejectReason *string
	Result       *string
	Error        *string
	DecidedAt    *time.Time
	ExecutedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Seq          int64
	DeletedAt    *time.Time
}

// AwaitingPlan is a plan waiting for a decision, with its capture text.
type AwaitingPlan struct {
	Plan
	CaptureBody      string
	CaptureStatus    string
	CaptureCreatedAt time.Time
}

const toolCallSelect = `
	SELECT id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status,
	       decided_by, reject_reason, result, error, decided_at, executed_at, created_at, updated_at
	FROM tool_calls
`

// ListAgentRuns returns live runs for a capture, oldest first.
func (s *Store) ListAgentRuns(ctx context.Context, captureID uuid.UUID) ([]AgentRun, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, capture_id, round, trigger, undo_call_id, COALESCE(model, ''),
		       COALESCE(prompt_name, ''), COALESCE(prompt_version, ''), tainted,
		       COALESCE(raw_output, ''), COALESCE(outcome, ''), COALESCE(summary, ''),
		       validation_errors, COALESCE(latency_ms, 0), created_at
		FROM agent_runs
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY round ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list agent runs: %w", err)
	}

	return collectScan(rows, "list agent runs", func(run *AgentRun) []any {
		return []any{
			&run.ID, &run.CaptureID, &run.Round, &run.Trigger, &run.UndoCallID, &run.Model,
			&run.PromptName, &run.PromptVersion, &run.Tainted, &run.RawOutput,
			&run.Outcome, &run.Summary, &run.ValidationErrors, &run.LatencyMS, &run.CreatedAt,
		}
	}, nil)
}

// NextAgentRound returns the next round number for a capture.
func (s *Store) NextAgentRound(ctx context.Context, captureID uuid.UUID) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(round), 0) FROM agent_runs WHERE capture_id = $1 AND deleted_at IS NULL
	`, captureID).Scan(&n); err != nil {
		return 0, fmt.Errorf("next agent round: %w", err)
	}

	return n + 1, nil
}

// LatestAgentRunID returns the latest live run for a capture.
func (s *Store) LatestAgentRunID(ctx context.Context, captureID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID

	err := s.db.QueryRow(ctx, `
		SELECT id FROM agent_runs
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY round DESC, created_at DESC
		LIMIT 1
	`, captureID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("latest agent run: %w", err)
	}

	return &id, nil
}

// MarkRunTainted records that a run saw untrusted tool output.
func (s *Store) MarkRunTainted(ctx context.Context, runID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE agent_runs SET tainted = true WHERE id = $1
	`, runID)
	if err != nil {
		return fmt.Errorf("mark run tainted: %w", err)
	}

	return nil
}

// InsertAgentRun inserts one agent round.
func (s *Store) InsertAgentRun(ctx context.Context, run AgentRun) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO agent_runs (
			id, capture_id, round, trigger, undo_call_id, model, prompt_name, prompt_version,
			tainted, raw_output, outcome, summary, validation_errors, latency_ms
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, run.ID, run.CaptureID, run.Round, run.Trigger, run.UndoCallID, nullIfEmpty(run.Model),
		nullIfEmpty(run.PromptName), nullIfEmpty(run.PromptVersion), run.Tainted,
		nullIfEmpty(run.RawOutput), nullIfEmpty(run.Outcome), nullIfEmpty(run.Summary),
		nullableJSON(run.ValidationErrors), run.LatencyMS)
	if err != nil {
		return fmt.Errorf("insert agent run: %w", err)
	}

	return nil
}

// ListPlansByCapture returns live plans for a capture.
func (s *Store) ListPlansByCapture(ctx context.Context, captureID uuid.UUID) ([]Plan, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, run_id, capture_id, summary, status, created_at, updated_at
		FROM plans
		WHERE capture_id = $1 AND deleted_at IS NULL
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}

	return collectScan(rows, "list plans", func(plan *Plan) []any {
		return []any{&plan.ID, &plan.RunID, &plan.CaptureID, &plan.Summary, &plan.Status, &plan.CreatedAt, &plan.UpdatedAt}
	}, nil)
}

// ListAwaitingPlans returns plans that still need a decision, oldest first.
func (s *Store) ListAwaitingPlans(ctx context.Context, status string) ([]AwaitingPlan, error) {
	rows, err := s.db.Query(ctx, `
		SELECT p.id, p.run_id, p.capture_id, p.summary, p.status, p.created_at, p.updated_at,
		       c.body, c.status, c.created_at
		FROM plans p
		JOIN captures c ON c.id = p.capture_id
		WHERE p.status = $1 AND p.deleted_at IS NULL AND c.deleted_at IS NULL
		ORDER BY p.created_at ASC, p.id ASC
	`, status)
	if err != nil {
		return nil, fmt.Errorf("list awaiting plans: %w", err)
	}

	return collectScan(rows, "list awaiting plans", func(item *AwaitingPlan) []any {
		return []any{
			&item.ID, &item.RunID, &item.CaptureID, &item.Summary, &item.Status, &item.CreatedAt, &item.UpdatedAt,
			&item.CaptureBody, &item.CaptureStatus, &item.CaptureCreatedAt,
		}
	}, nil)
}

// InsertPlan inserts a plan awaiting approval.
func (s *Store) InsertPlan(ctx context.Context, id, runID, captureID uuid.UUID, summary string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO plans (id, run_id, capture_id, summary, status)
		VALUES ($1, $2, $3, $4, 'awaiting_approval')
	`, id, runID, captureID, summary)
	if err != nil {
		return fmt.Errorf("insert plan: %w", err)
	}

	return nil
}

// GetPlanForUpdate locks a live plan.
func (s *Store) GetPlanForUpdate(ctx context.Context, id uuid.UUID) (Plan, error) {
	var plan Plan

	err := s.db.QueryRow(ctx, `
		SELECT id, run_id, capture_id, summary, status, created_at, updated_at
		FROM plans
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id).Scan(&plan.ID, &plan.RunID, &plan.CaptureID, &plan.Summary, &plan.Status, &plan.CreatedAt, &plan.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, ErrNotFound
	}

	if err != nil {
		return Plan{}, fmt.Errorf("lock plan: %w", err)
	}

	return plan, nil
}

// UpdatePlanStatus sets a plan status.
func (s *Store) UpdatePlanStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE plans SET status = $2, updated_at = now() WHERE id = $1
	`, id, status)
	if err != nil {
		return fmt.Errorf("mark plan executing: %w", err)
	}

	return nil
}

// FinishPlan marks a plan finished when it is still in from. n is rows updated.
func (s *Store) FinishPlan(ctx context.Context, id uuid.UUID, from string) (int64, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE plans SET status = 'finished', updated_at = now()
		WHERE id = $1 AND status = $2 AND deleted_at IS NULL
	`, id, from)
	if err != nil {
		return 0, fmt.Errorf("finish plan: %w", err)
	}

	return tag.RowsAffected(), nil
}

// CancelAwaitingPlans cancels awaiting plans on a capture.
func (s *Store) CancelAwaitingPlans(ctx context.Context, captureID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE plans
		SET status = 'cancelled', updated_at = now()
		WHERE capture_id = $1 AND status = 'awaiting_approval' AND deleted_at IS NULL
	`, captureID)
	if err != nil {
		return fmt.Errorf("cancel plans: %w", err)
	}

	return nil
}

// ListToolCallsByPlanIDs returns live calls for the given plans.
func (s *Store) ListToolCallsByPlanIDs(ctx context.Context, planIDs []uuid.UUID) ([]ToolCall, error) {
	if len(planIDs) == 0 {
		return nil, nil
	}

	rows, err := s.db.Query(ctx, toolCallSelect+`
		WHERE plan_id = ANY($1) AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, planIDs)
	if err != nil {
		return nil, fmt.Errorf("list tool calls: %w", err)
	}

	return collect(rows, "list tool calls", scanToolCall)
}

// ListToolCallsByCapture returns live calls for a capture, in round order.
func (s *Store) ListToolCallsByCapture(ctx context.Context, captureID uuid.UUID) ([]ToolCall, error) {
	rows, err := s.db.Query(ctx, toolCallSelect+`
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list capture tool calls: %w", err)
	}

	return collect(rows, "list capture tool calls", scanToolCall)
}

// CountToolCallsByRun counts live calls on a run.
func (s *Store) CountToolCallsByRun(ctx context.Context, runID uuid.UUID) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM tool_calls
		WHERE run_id = $1 AND deleted_at IS NULL
	`, runID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count run tool calls: %w", err)
	}

	return n, nil
}

// GetToolCall returns a live tool call.
func (s *Store) GetToolCall(ctx context.Context, id uuid.UUID) (ToolCall, error) {
	call, err := scanToolCall(s.db.QueryRow(ctx, toolCallSelect+`
		WHERE id = $1 AND deleted_at IS NULL
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ToolCall{}, ErrNotFound
	}

	if err != nil {
		return ToolCall{}, fmt.Errorf("get tool call: %w", err)
	}

	return call, nil
}

// GetToolCallForUpdate locks a live tool call.
func (s *Store) GetToolCallForUpdate(ctx context.Context, id uuid.UUID) (ToolCall, error) {
	call, err := scanToolCall(s.db.QueryRow(ctx, toolCallSelect+`
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ToolCall{}, ErrNotFound
	}

	if err != nil {
		return ToolCall{}, fmt.Errorf("lock tool call: %w", err)
	}

	return call, nil
}

// InsertToolCall inserts a tool call.
func (s *Store) InsertToolCall(ctx context.Context, call ToolCall) error {
	status := call.Status
	if status == "" {
		status = "proposed"
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO tool_calls (
			id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status, result, error, executed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, call.ID, call.RunID, call.PlanID, call.CaptureID, call.Position, call.Server, call.Tool, call.Arguments, call.Summary, status, call.Result, call.Error, call.ExecutedAt)
	if err != nil {
		return fmt.Errorf("insert tool call: %w", err)
	}

	return nil
}

// CancelOpenToolCalls cancels proposed and approved calls on a capture.
func (s *Store) CancelOpenToolCalls(ctx context.Context, captureID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE tool_calls
		SET status = 'cancelled', updated_at = now()
		WHERE capture_id = $1 AND status IN ('proposed', 'approved') AND deleted_at IS NULL
	`, captureID)
	if err != nil {
		return fmt.Errorf("cancel tool calls: %w", err)
	}

	return nil
}

// StoreCallDecision records an approval or rejection.
func (s *Store) StoreCallDecision(ctx context.Context, id uuid.UUID, status, decidedBy string, rejectReason any, decidedAt time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE tool_calls
		SET status = $2, decided_by = $3, reject_reason = $4, decided_at = $5, updated_at = now()
		WHERE id = $1
	`, id, status, decidedBy, rejectReason, decidedAt)
	if err != nil {
		return fmt.Errorf("store call decision: %w", err)
	}

	return nil
}

// CountPlanDecisions counts proposed and approved calls on a plan.
func (s *Store) CountPlanDecisions(ctx context.Context, planID uuid.UUID) (proposed, approved int, err error) {
	if err := s.db.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE status = 'proposed'),
			count(*) FILTER (WHERE status = 'approved')
		FROM tool_calls
		WHERE plan_id = $1 AND deleted_at IS NULL
	`, planID).Scan(&proposed, &approved); err != nil {
		return 0, 0, fmt.Errorf("count plan decisions: %w", err)
	}

	return proposed, approved, nil
}

// ListApprovedCallIDs returns approved call IDs on a plan, in position order.
func (s *Store) ListApprovedCallIDs(ctx context.Context, planID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id FROM tool_calls
		WHERE plan_id = $1 AND status = 'approved' AND deleted_at IS NULL
		ORDER BY position ASC
	`, planID)
	if err != nil {
		return nil, fmt.Errorf("list approved calls: %w", err)
	}

	return collectUUIDs(rows, "list approved calls")
}

// MarkCallExecuting marks an approved call as executing.
func (s *Store) MarkCallExecuting(ctx context.Context, id uuid.UUID, executedAt time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE tool_calls
		SET status = 'executing', executed_at = $2, updated_at = now()
		WHERE id = $1
	`, id, executedAt)
	if err != nil {
		return fmt.Errorf("mark call executing: %w", err)
	}

	return nil
}

// StoreCallOutcome writes the result of an executed call.
func (s *Store) StoreCallOutcome(ctx context.Context, id uuid.UUID, status string, result, execErr *string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE tool_calls
		SET status = $2, result = $3, error = $4, updated_at = now()
		WHERE id = $1
	`, id, status, result, execErr)
	if err != nil {
		return fmt.Errorf("store call outcome: %w", err)
	}

	return nil
}

// CountUnsettledCalls counts calls that are not yet in a terminal status.
func (s *Store) CountUnsettledCalls(ctx context.Context, planID uuid.UUID) (int, error) {
	var pending int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM tool_calls
		WHERE plan_id = $1 AND deleted_at IS NULL
		  AND status NOT IN ('rejected', 'cancelled', 'done', 'failed', 'unknown')
	`, planID).Scan(&pending); err != nil {
		return 0, fmt.Errorf("count unsettled calls: %w", err)
	}

	return pending, nil
}

// ListUnknownCalls returns unknown calls on a capture.
func (s *Store) ListUnknownCalls(ctx context.Context, captureID uuid.UUID) ([]ToolCall, error) {
	rows, err := s.db.Query(ctx, toolCallSelect+`
		WHERE capture_id = $1 AND status = 'unknown' AND deleted_at IS NULL
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list unknown calls: %w", err)
	}

	return collect(rows, "list unknown calls", scanToolCall)
}

// ActivityCall is a settled impure call with its capture text.
type ActivityCall struct {
	ToolCall
	CaptureBody   string
	CaptureStatus string
}

// ListActivityCalls returns settled calls, newest first.
func (s *Store) ListActivityCalls(ctx context.Context) ([]ActivityCall, error) {
	rows, err := s.db.Query(ctx, `
		SELECT c.id, c.run_id, c.plan_id, c.capture_id, c.position, c.server, c.tool, c.arguments, c.summary, c.status,
		       c.decided_by, c.reject_reason, c.result, c.error, c.decided_at, c.executed_at, c.created_at, c.updated_at,
		       cap.body, cap.status
		FROM tool_calls c
		JOIN captures cap ON cap.id = c.capture_id
		WHERE c.deleted_at IS NULL AND cap.deleted_at IS NULL
		  AND c.status IN ('done', 'failed', 'unknown')
		ORDER BY COALESCE(c.executed_at, c.updated_at) DESC, c.id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", err)
	}

	return collectScan(rows, "list activity", func(item *ActivityCall) []any {
		return []any{
			&item.ID, &item.RunID, &item.PlanID, &item.CaptureID, &item.Position, &item.Server, &item.Tool,
			&item.Arguments, &item.Summary, &item.Status, &item.DecidedBy, &item.RejectReason,
			&item.Result, &item.Error, &item.DecidedAt, &item.ExecutedAt, &item.CreatedAt, &item.UpdatedAt,
			&item.CaptureBody, &item.CaptureStatus,
		}
	}, nil)
}

// ListDoneCalls returns successful calls on a capture.
func (s *Store) ListDoneCalls(ctx context.Context, captureID uuid.UUID) ([]ToolCall, error) {
	rows, err := s.db.Query(ctx, toolCallSelect+`
		WHERE capture_id = $1 AND status = 'done' AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list successful calls: %w", err)
	}

	return collect(rows, "list successful calls", scanToolCall)
}

func scanToolCall(row rowScanner) (ToolCall, error) {
	var call ToolCall

	err := row.Scan(
		&call.ID, &call.RunID, &call.PlanID, &call.CaptureID, &call.Position, &call.Server, &call.Tool,
		&call.Arguments, &call.Summary, &call.Status, &call.DecidedBy, &call.RejectReason,
		&call.Result, &call.Error, &call.DecidedAt, &call.ExecutedAt, &call.CreatedAt, &call.UpdatedAt,
	)

	return call, err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}

	return s
}

func nullableJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}

	return raw
}
