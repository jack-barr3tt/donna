package triage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/integrations"
)

// Run is a stored triage run.
type Run struct {
	ID               uuid.UUID
	CaptureID        uuid.UUID
	Round            int
	Trigger          string
	Model            string
	PromptName       string
	PromptVersion    string
	Context          json.RawMessage
	Passes           json.RawMessage
	RawOutput        string
	Plan             json.RawMessage
	ValidationErrors json.RawMessage
	Outcome          string
	LatencyMS        int
	CreatedAt        time.Time
}

// Action is a stored action row.
type Action struct {
	ID           uuid.UUID
	TriageRunID  uuid.UUID
	CaptureID    uuid.UUID
	Type         string
	Params       json.RawMessage
	DependsOn    []uuid.UUID
	Display      integrations.Display
	Rationale    string
	Confidence   float64
	ApprovalMode string
	Status       string
	ExternalRef  json.RawMessage
	Undo         json.RawMessage
	Error        *string
	ExecutedAt   *time.Time
	UndoneAt     *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Store reads and writes triage runs and actions.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a triage store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) nextRound(ctx context.Context, tx pgx.Tx, captureID uuid.UUID) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(round), 0) FROM triage_runs WHERE capture_id = $1 AND deleted_at IS NULL
	`, captureID).Scan(&n); err != nil {
		return 0, fmt.Errorf("next triage round: %w", err)
	}
	return n + 1, nil
}

func (s *Store) insertRun(ctx context.Context, tx pgx.Tx, run Run) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO triage_runs (
			id, capture_id, round, trigger, model, prompt_name, prompt_version,
			context, passes, raw_output, plan, validation_errors, outcome, latency_ms
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, run.ID, run.CaptureID, run.Round, run.Trigger, nullIfEmpty(run.Model), nullIfEmpty(run.PromptName),
		nullIfEmpty(run.PromptVersion), run.Context, run.Passes, nullIfEmpty(run.RawOutput),
		nullableJSON(run.Plan), nullableJSON(run.ValidationErrors), nullIfEmpty(run.Outcome), run.LatencyMS)
	if err != nil {
		return fmt.Errorf("insert triage run: %w", err)
	}
	return nil
}

func (s *Store) insertAction(ctx context.Context, tx pgx.Tx, action Action) error {
	display, err := json.Marshal(action.Display)
	if err != nil {
		return fmt.Errorf("encode display: %w", err)
	}
	deps := action.DependsOn
	if deps == nil {
		deps = []uuid.UUID{}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO actions (
			id, triage_run_id, capture_id, type, params, depends_on, display,
			rationale, confidence, approval_mode, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, action.ID, action.TriageRunID, action.CaptureID, action.Type, action.Params, deps, display,
		action.Rationale, action.Confidence, action.ApprovalMode, action.Status)
	if err != nil {
		return fmt.Errorf("insert action: %w", err)
	}
	return nil
}

// RunsByCapture returns runs for a capture, oldest first.
func (s *Store) RunsByCapture(ctx context.Context, captureID uuid.UUID) ([]Run, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, capture_id, round, trigger, COALESCE(model, ''), COALESCE(prompt_name, ''),
		       COALESCE(prompt_version, ''), context, passes, COALESCE(raw_output, ''), plan,
		       validation_errors, COALESCE(outcome, ''), COALESCE(latency_ms, 0), created_at
		FROM triage_runs
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY round ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list triage runs: %w", err)
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var run Run
		if err := rows.Scan(
			&run.ID, &run.CaptureID, &run.Round, &run.Trigger, &run.Model, &run.PromptName,
			&run.PromptVersion, &run.Context, &run.Passes, &run.RawOutput, &run.Plan,
			&run.ValidationErrors, &run.Outcome, &run.LatencyMS, &run.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan triage run: %w", err)
		}
		out = append(out, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list triage runs: %w", err)
	}
	if out == nil {
		out = []Run{}
	}
	return out, nil
}

// ActionsByCapture returns actions for a capture, oldest first.
func (s *Store) ActionsByCapture(ctx context.Context, captureID uuid.UUID) ([]Action, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, triage_run_id, capture_id, type, params, depends_on, display,
		       rationale, confidence, approval_mode, status, external_ref, undo, error,
		       executed_at, undone_at, created_at, updated_at
		FROM actions
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC, id ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer rows.Close()
	var out []Action
	for rows.Next() {
		action, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, action)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	if out == nil {
		out = []Action{}
	}
	return out, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAction(row rowScanner) (Action, error) {
	var action Action
	var display []byte
	if err := row.Scan(
		&action.ID, &action.TriageRunID, &action.CaptureID, &action.Type, &action.Params, &action.DependsOn,
		&display, &action.Rationale, &action.Confidence, &action.ApprovalMode, &action.Status,
		&action.ExternalRef, &action.Undo, &action.Error, &action.ExecutedAt, &action.UndoneAt,
		&action.CreatedAt, &action.UpdatedAt,
	); err != nil {
		return Action{}, fmt.Errorf("scan action: %w", err)
	}
	if len(display) > 0 {
		if err := json.Unmarshal(display, &action.Display); err != nil {
			return Action{}, fmt.Errorf("decode display: %w", err)
		}
	}
	if action.DependsOn == nil {
		action.DependsOn = []uuid.UUID{}
	}
	return action, nil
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
