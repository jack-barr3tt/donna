package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TriageRunRecord is a triage run summary as returned by pull.
type TriageRunRecord struct {
	Type          string     `json:"type"`
	ID            uuid.UUID  `json:"id"`
	CaptureID     uuid.UUID  `json:"capture_id"`
	Round         int        `json:"round"`
	Trigger       string     `json:"trigger"`
	Model         *string    `json:"model"`
	PromptName    *string    `json:"prompt_name"`
	PromptVersion *string    `json:"prompt_version"`
	Outcome       *string    `json:"outcome"`
	LatencyMS     *int       `json:"latency_ms"`
	CreatedAt     time.Time  `json:"created_at"`
	Seq           int64      `json:"seq"`
	DeletedAt     *time.Time `json:"deleted_at"`
}

// ActionRecord is an action row as returned by pull, including tombstones.
type ActionRecord struct {
	Type         string         `json:"type"`
	ID           uuid.UUID      `json:"id"`
	TriageRunID  uuid.UUID      `json:"triage_run_id"`
	CaptureID    uuid.UUID      `json:"capture_id"`
	ActionType   string         `json:"action_type"`
	Params       map[string]any `json:"params"`
	DependsOn    []uuid.UUID    `json:"depends_on"`
	Display      map[string]any `json:"display"`
	Rationale    string         `json:"rationale"`
	Confidence   float64        `json:"confidence"`
	ApprovalMode string         `json:"approval_mode"`
	Status       string         `json:"status"`
	ExternalRef  map[string]any `json:"external_ref"`
	Undo         map[string]any `json:"undo"`
	Error        *string        `json:"error"`
	ExecutedAt   *time.Time     `json:"executed_at"`
	UndoneAt     *time.Time     `json:"undone_at"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Seq          int64          `json:"seq"`
	DeletedAt    *time.Time     `json:"deleted_at"`
}

// RegisterTriage adds pull sources for triage run summaries and actions.
func RegisterTriage(r *Registry) {
	r.RegisterPull(pullTriageRuns)
	r.RegisterPull(pullActions)
}

func pullTriageRuns(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, capture_id, round, trigger, model, prompt_name, prompt_version,
		       outcome, latency_ms, created_at, seq, deleted_at
		FROM triage_runs
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull triage runs: %w", err)
	}
	defer rows.Close()

	var out []Record
	for rows.Next() {
		var rec TriageRunRecord
		if err := rows.Scan(
			&rec.ID, &rec.CaptureID, &rec.Round, &rec.Trigger, &rec.Model, &rec.PromptName,
			&rec.PromptVersion, &rec.Outcome, &rec.LatencyMS, &rec.CreatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan triage run: %w", err)
		}
		rec.Type = "triage_run"
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull triage runs: %w", err)
	}
	return out, nil
}

func pullActions(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, triage_run_id, capture_id, type, params, depends_on, display,
		       rationale, confidence, approval_mode, status, external_ref, undo, error,
		       executed_at, undone_at, created_at, updated_at, seq, deleted_at
		FROM actions
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull actions: %w", err)
	}
	defer rows.Close()

	var out []Record
	for rows.Next() {
		var rec ActionRecord
		var params, display, external, undo []byte
		if err := rows.Scan(
			&rec.ID, &rec.TriageRunID, &rec.CaptureID, &rec.ActionType, &params, &rec.DependsOn, &display,
			&rec.Rationale, &rec.Confidence, &rec.ApprovalMode, &rec.Status, &external, &undo, &rec.Error,
			&rec.ExecutedAt, &rec.UndoneAt, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan action: %w", err)
		}
		rec.Type = "action"
		rec.Params = decodeObject(params)
		rec.Display = decodeObject(display)
		rec.ExternalRef = decodeObject(external)
		rec.Undo = decodeObject(undo)
		if rec.DependsOn == nil {
			rec.DependsOn = []uuid.UUID{}
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull actions: %w", err)
	}
	return out, nil
}

func decodeObject(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}
