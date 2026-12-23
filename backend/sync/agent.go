package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AgentRunRecord is an agent run summary as returned by pull.
type AgentRunRecord struct {
	Type          string     `json:"type"`
	ID            uuid.UUID  `json:"id"`
	CaptureID     uuid.UUID  `json:"capture_id"`
	Round         int        `json:"round"`
	Trigger       string     `json:"trigger"`
	UndoCallID    *uuid.UUID `json:"undo_call_id"`
	Model         *string    `json:"model"`
	PromptName    *string    `json:"prompt_name"`
	PromptVersion *string    `json:"prompt_version"`
	Outcome       *string    `json:"outcome"`
	Summary       *string    `json:"summary"`
	Tainted       bool       `json:"tainted"`
	LatencyMS     *int       `json:"latency_ms"`
	CreatedAt     time.Time  `json:"created_at"`
	Seq           int64      `json:"seq"`
	DeletedAt     *time.Time `json:"deleted_at"`
}

// PlanRecord is a plan row as returned by pull, including tombstones.
type PlanRecord struct {
	Type      string     `json:"type"`
	ID        uuid.UUID  `json:"id"`
	RunID     uuid.UUID  `json:"run_id"`
	CaptureID uuid.UUID  `json:"capture_id"`
	Summary   string     `json:"summary"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	Seq       int64      `json:"seq"`
	DeletedAt *time.Time `json:"deleted_at"`
}

// ToolCallRecord is a tool call row as returned by pull, including tombstones.
type ToolCallRecord struct {
	Type         string         `json:"type"`
	ID           uuid.UUID      `json:"id"`
	PlanID       uuid.UUID      `json:"plan_id"`
	CaptureID    uuid.UUID      `json:"capture_id"`
	Position     int            `json:"position"`
	Server       string         `json:"server"`
	Tool         string         `json:"tool"`
	Arguments    map[string]any `json:"arguments"`
	Summary      string         `json:"summary"`
	Status       string         `json:"status"`
	DecidedBy    *string        `json:"decided_by"`
	RejectReason *string        `json:"reject_reason"`
	Result       *string        `json:"result"`
	Error        *string        `json:"error"`
	DecidedAt    *time.Time     `json:"decided_at"`
	ExecutedAt   *time.Time     `json:"executed_at"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Seq          int64          `json:"seq"`
	DeletedAt    *time.Time     `json:"deleted_at"`
}

// RegisterAgent adds pull sources for agent runs, plans and tool calls.
func RegisterAgent(r *Registry) {
	r.RegisterPull(pullAgentRuns)
	r.RegisterPull(pullPlans)
	r.RegisterPull(pullToolCalls)
}

func pullAgentRuns(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, capture_id, round, trigger, undo_call_id, model, prompt_name, prompt_version,
		       outcome, summary, tainted, latency_ms, created_at, seq, deleted_at
		FROM agent_runs
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull agent runs: %w", err)
	}
	defer rows.Close()

	var out []Record

	for rows.Next() {
		var rec AgentRunRecord
		if err := rows.Scan(
			&rec.ID, &rec.CaptureID, &rec.Round, &rec.Trigger, &rec.UndoCallID, &rec.Model, &rec.PromptName,
			&rec.PromptVersion, &rec.Outcome, &rec.Summary, &rec.Tainted, &rec.LatencyMS, &rec.CreatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent run: %w", err)
		}

		rec.Type = "agent_run"
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull agent runs: %w", err)
	}

	return out, nil
}

func pullPlans(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, run_id, capture_id, summary, status, created_at, updated_at, seq, deleted_at
		FROM plans
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull plans: %w", err)
	}
	defer rows.Close()

	var out []Record

	for rows.Next() {
		var rec PlanRecord
		if err := rows.Scan(
			&rec.ID, &rec.RunID, &rec.CaptureID, &rec.Summary, &rec.Status,
			&rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}

		rec.Type = "plan"
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull plans: %w", err)
	}

	return out, nil
}

func pullToolCalls(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, plan_id, capture_id, position, server, tool, arguments, summary, status,
		       decided_by, reject_reason, result, error, decided_at, executed_at,
		       created_at, updated_at, seq, deleted_at
		FROM tool_calls
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull tool calls: %w", err)
	}
	defer rows.Close()

	var out []Record

	for rows.Next() {
		var (
			rec       ToolCallRecord
			arguments []byte
		)
		if err := rows.Scan(
			&rec.ID, &rec.PlanID, &rec.CaptureID, &rec.Position, &rec.Server, &rec.Tool, &arguments,
			&rec.Summary, &rec.Status, &rec.DecidedBy, &rec.RejectReason, &rec.Result, &rec.Error,
			&rec.DecidedAt, &rec.ExecutedAt, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tool call: %w", err)
		}

		rec.Type = "tool_call"
		rec.Arguments = decodeObject(arguments)
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull tool calls: %w", err)
	}

	return out, nil
}

func decodeObject(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}

	if out == nil {
		return map[string]any{}
	}

	return out
}
