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

// VisibleSeqSQL is the pull predicate that keeps a client from skipping a seq
// assigned by a transaction that has not committed yet.
const VisibleSeqSQL = `seq > $1 AND xmin::text::bigint < pg_snapshot_xmin(pg_current_snapshot())::text::bigint`

// CaptureSync is a capture row as returned by pull, including tombstones.
type CaptureSync struct {
	ID               uuid.UUID
	Source           string
	Body             string
	TranscriptSource *string
	CapturedAt       time.Time
	CapturedTZ       string
	Metadata         map[string]any
	Trust            string
	ParentCaptureID  *uuid.UUID
	Status           string
	StatusReason     *string
	ResolvedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Seq              int64
	DeletedAt        *time.Time
}

// AgentRunSync is an agent run summary as returned by pull.
type AgentRunSync struct {
	ID            uuid.UUID
	CaptureID     uuid.UUID
	Round         int
	Trigger       string
	Model         *string
	PromptName    *string
	PromptVersion *string
	Outcome       *string
	Summary       *string
	Tainted       bool
	LatencyMS     *int
	CreatedAt     time.Time
	Seq           int64
	DeletedAt     *time.Time
}

// BeginRepeatableRead starts a read-only repeatable-read transaction.
func (s *Store) BeginRepeatableRead(ctx context.Context) (pgx.Tx, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("begin pull: %w", err)
	}

	return tx, nil
}

// WithRepeatableRead runs fn in a read-only repeatable-read transaction.
func (s *Store) WithRepeatableRead(ctx context.Context, fn func(*Store) error) error {
	tx, err := s.BeginRepeatableRead(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(s.Using(tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

// LookupAppliedOp returns a stored push result. found is false when none exists.
func (s *Store) LookupAppliedOp(ctx context.Context, id uuid.UUID) ([]byte, bool, error) {
	var raw []byte

	err := s.db.QueryRow(ctx, `SELECT result FROM applied_ops WHERE op_id = $1`, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("lookup applied op: %w", err)
	}

	return raw, true, nil
}

// InsertAppliedOp stores a push result.
func (s *Store) InsertAppliedOp(ctx context.Context, id uuid.UUID, opType string, result []byte) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO applied_ops (op_id, type, result) VALUES ($1, $2, $3)
	`, id, opType, result)
	if err != nil {
		return fmt.Errorf("insert applied op: %w", err)
	}

	return nil
}

// PullCaptures returns capture rows with seq > since.
func (s *Store) PullCaptures(ctx context.Context, since int64, limit int) ([]CaptureSync, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, source, body, transcript_source, captured_at, captured_tz, metadata,
		       trust, parent_capture_id, status, status_reason, resolved_at,
		       created_at, updated_at, seq, deleted_at
		FROM captures
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull captures: %w", err)
	}

	return collect(rows, "pull captures", scanCaptureSync)
}

// PullAttachments returns attachment rows with seq > since.
func (s *Store) PullAttachments(ctx context.Context, since int64, limit int) ([]Attachment, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, capture_id, kind, content_type, bytes, sha256, width, height,
		       uploaded_at, purged_at, seq, deleted_at
		FROM attachments
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull attachments: %w", err)
	}

	return collectScan(rows, "pull attachments", func(rec *Attachment) []any {
		return []any{
			&rec.ID, &rec.CaptureID, &rec.Kind, &rec.ContentType, &rec.Bytes, &rec.SHA256,
			&rec.Width, &rec.Height, &rec.UploadedAt, &rec.PurgedAt, &rec.Seq, &rec.DeletedAt,
		}
	}, nil)
}

// PullAgentRuns returns agent run rows with seq > since.
func (s *Store) PullAgentRuns(ctx context.Context, since int64, limit int) ([]AgentRunSync, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, capture_id, round, trigger, model, prompt_name, prompt_version,
		       outcome, summary, tainted, latency_ms, created_at, seq, deleted_at
		FROM agent_runs
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull agent runs: %w", err)
	}

	return collectScan(rows, "pull agent runs", func(rec *AgentRunSync) []any {
		return []any{
			&rec.ID, &rec.CaptureID, &rec.Round, &rec.Trigger, &rec.Model, &rec.PromptName,
			&rec.PromptVersion, &rec.Outcome, &rec.Summary, &rec.Tainted, &rec.LatencyMS, &rec.CreatedAt, &rec.Seq, &rec.DeletedAt,
		}
	}, nil)
}

// PullPlans returns plan rows with seq > since.
func (s *Store) PullPlans(ctx context.Context, since int64, limit int) ([]Plan, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, run_id, capture_id, summary, status, created_at, updated_at, seq, deleted_at
		FROM plans
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull plans: %w", err)
	}

	return collectScan(rows, "pull plans", func(rec *Plan) []any {
		return []any{
			&rec.ID, &rec.RunID, &rec.CaptureID, &rec.Summary, &rec.Status,
			&rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		}
	}, nil)
}

// PullToolCalls returns tool call rows with seq > since.
func (s *Store) PullToolCalls(ctx context.Context, since int64, limit int) ([]ToolCall, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status,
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

	return collectScan(rows, "pull tool calls", func(rec *ToolCall) []any {
		return []any{
			&rec.ID, &rec.RunID, &rec.PlanID, &rec.CaptureID, &rec.Position, &rec.Server, &rec.Tool, &rec.Arguments,
			&rec.Summary, &rec.Status, &rec.DecidedBy, &rec.RejectReason, &rec.Result, &rec.Error,
			&rec.DecidedAt, &rec.ExecutedAt, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		}
	}, nil)
}

// PullClarifications returns clarification rows with seq > since.
func (s *Store) PullClarifications(ctx context.Context, since int64, limit int) ([]Clarification, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, run_id, capture_id, position, prompt, kind, options, status,
		       created_at, updated_at, seq, deleted_at
		FROM clarifications
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull clarifications: %w", err)
	}

	return collectScan(rows, "pull clarifications", func(rec *Clarification) []any {
		return []any{
			&rec.ID, &rec.RunID, &rec.CaptureID, &rec.Position, &rec.Prompt, &rec.Kind, &rec.Options,
			&rec.Status, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		}
	}, nil)
}

// PullClarificationAnswers returns answer rows with seq > since.
func (s *Store) PullClarificationAnswers(ctx context.Context, since int64, limit int) ([]ClarificationAnswer, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, clarification_id, option_ids, value, text, skipped, answered_at, received_at, seq, deleted_at
		FROM clarification_answers
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull clarification answers: %w", err)
	}

	return collectScan(rows, "pull clarification answers", func(rec *ClarificationAnswer) []any {
		return []any{
			&rec.ID, &rec.ClarificationID, &rec.OptionIDs, &rec.Value, &rec.Text, &rec.Skipped,
			&rec.AnsweredAt, &rec.ReceivedAt, &rec.Seq, &rec.DeletedAt,
		}
	}, func(rec *ClarificationAnswer) {
		if rec.OptionIDs == nil {
			rec.OptionIDs = []string{}
		}
	})
}

// PullMemories returns memory rows with seq > since.
func (s *Store) PullMemories(ctx context.Context, since int64, limit int) ([]Memory, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull memories: %w", err)
	}

	return scanMemories(rows, "pull memories")
}

// PullMemoryLinks returns memory link rows with seq > since.
func (s *Store) PullMemoryLinks(ctx context.Context, since int64, limit int) ([]MemoryLink, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, from_id, to_id, relation, created_at, updated_at, seq, deleted_at
		FROM memory_links
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull memory links: %w", err)
	}

	return collectScan(rows, "pull memory links", func(rec *MemoryLink) []any {
		return []any{&rec.ID, &rec.FromID, &rec.ToID, &rec.Relation, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt}
	}, nil)
}

func scanCaptureSync(row rowScanner) (CaptureSync, error) {
	var (
		rec  CaptureSync
		meta []byte
	)
	if err := row.Scan(
		&rec.ID, &rec.Source, &rec.Body, &rec.TranscriptSource, &rec.CapturedAt, &rec.CapturedTZ, &meta,
		&rec.Trust, &rec.ParentCaptureID, &rec.Status, &rec.StatusReason, &rec.ResolvedAt,
		&rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
	); err != nil {
		return CaptureSync{}, err
	}

	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &rec.Metadata); err != nil {
			return CaptureSync{}, fmt.Errorf("decode capture metadata: %w", err)
		}
	}

	if rec.Metadata == nil {
		rec.Metadata = map[string]any{}
	}

	return rec, nil
}
