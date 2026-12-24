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

// AttachmentSync is attachment metadata as returned by pull.
type AttachmentSync struct {
	ID          uuid.UUID
	CaptureID   uuid.UUID
	Kind        string
	ContentType string
	Bytes       *int64
	SHA256      *string
	Width       *int
	Height      *int
	UploadedAt  *time.Time
	PurgedAt    *time.Time
	Seq         int64
	DeletedAt   *time.Time
}

// AgentRunSync is an agent run summary as returned by pull.
type AgentRunSync struct {
	ID            uuid.UUID
	CaptureID     uuid.UUID
	Round         int
	Trigger       string
	UndoCallID    *uuid.UUID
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

// PlanSync is a plan row as returned by pull, including tombstones.
type PlanSync struct {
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

// ToolCallSync is a tool call row as returned by pull, including tombstones.
type ToolCallSync struct {
	ID           uuid.UUID
	PlanID       uuid.UUID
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

// ClarificationSync is a clarification row as returned by pull.
type ClarificationSync struct {
	ID        uuid.UUID
	RunID     *uuid.UUID
	CaptureID uuid.UUID
	Position  int
	Prompt    string
	Kind      string
	Options   json.RawMessage
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
	Seq       int64
	DeletedAt *time.Time
}

// ClarificationAnswerSync is an answer row as returned by pull.
type ClarificationAnswerSync struct {
	ID              uuid.UUID
	ClarificationID uuid.UUID
	OptionIDs       []string
	Value           *string
	Text            *string
	Skipped         bool
	AnsweredAt      time.Time
	ReceivedAt      time.Time
	Seq             int64
	DeletedAt       *time.Time
}

// MemorySync is a memory row as returned by pull.
type MemorySync struct {
	ID              uuid.UUID
	Subject         string
	Content         string
	Tags            []string
	Pinned          bool
	Confirmed       bool
	SourceCaptureID *uuid.UUID
	LastUsedAt      *time.Time
	UseCount        int
	ClientTime      time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Seq             int64
	DeletedAt       *time.Time
}

// MemoryLinkSync is a memory link row as returned by pull.
type MemoryLinkSync struct {
	ID        uuid.UUID
	FromID    uuid.UUID
	ToID      uuid.UUID
	Relation  string
	CreatedAt time.Time
	UpdatedAt time.Time
	Seq       int64
	DeletedAt *time.Time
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
	defer rows.Close()

	var out []CaptureSync

	for rows.Next() {
		var (
			rec  CaptureSync
			meta []byte
		)
		if err := rows.Scan(
			&rec.ID, &rec.Source, &rec.Body, &rec.TranscriptSource, &rec.CapturedAt, &rec.CapturedTZ, &meta,
			&rec.Trust, &rec.ParentCaptureID, &rec.Status, &rec.StatusReason, &rec.ResolvedAt,
			&rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan capture: %w", err)
		}

		if len(meta) > 0 {
			if err := json.Unmarshal(meta, &rec.Metadata); err != nil {
				return nil, fmt.Errorf("decode capture metadata: %w", err)
			}
		}

		if rec.Metadata == nil {
			rec.Metadata = map[string]any{}
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull captures: %w", err)
	}

	return out, nil
}

// PullAttachments returns attachment rows with seq > since.
func (s *Store) PullAttachments(ctx context.Context, since int64, limit int) ([]AttachmentSync, error) {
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
	defer rows.Close()

	var out []AttachmentSync

	for rows.Next() {
		var rec AttachmentSync
		if err := rows.Scan(
			&rec.ID, &rec.CaptureID, &rec.Kind, &rec.ContentType, &rec.Bytes, &rec.SHA256,
			&rec.Width, &rec.Height, &rec.UploadedAt, &rec.PurgedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan attachment: %w", err)
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull attachments: %w", err)
	}

	return out, nil
}

// PullAgentRuns returns agent run rows with seq > since.
func (s *Store) PullAgentRuns(ctx context.Context, since int64, limit int) ([]AgentRunSync, error) {
	rows, err := s.db.Query(ctx, `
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

	var out []AgentRunSync

	for rows.Next() {
		var rec AgentRunSync
		if err := rows.Scan(
			&rec.ID, &rec.CaptureID, &rec.Round, &rec.Trigger, &rec.UndoCallID, &rec.Model, &rec.PromptName,
			&rec.PromptVersion, &rec.Outcome, &rec.Summary, &rec.Tainted, &rec.LatencyMS, &rec.CreatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent run: %w", err)
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull agent runs: %w", err)
	}

	return out, nil
}

// PullPlans returns plan rows with seq > since.
func (s *Store) PullPlans(ctx context.Context, since int64, limit int) ([]PlanSync, error) {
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
	defer rows.Close()

	var out []PlanSync

	for rows.Next() {
		var rec PlanSync
		if err := rows.Scan(
			&rec.ID, &rec.RunID, &rec.CaptureID, &rec.Summary, &rec.Status,
			&rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull plans: %w", err)
	}

	return out, nil
}

// PullToolCalls returns tool call rows with seq > since.
func (s *Store) PullToolCalls(ctx context.Context, since int64, limit int) ([]ToolCallSync, error) {
	rows, err := s.db.Query(ctx, `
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

	var out []ToolCallSync

	for rows.Next() {
		var rec ToolCallSync
		if err := rows.Scan(
			&rec.ID, &rec.PlanID, &rec.CaptureID, &rec.Position, &rec.Server, &rec.Tool, &rec.Arguments,
			&rec.Summary, &rec.Status, &rec.DecidedBy, &rec.RejectReason, &rec.Result, &rec.Error,
			&rec.DecidedAt, &rec.ExecutedAt, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tool call: %w", err)
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull tool calls: %w", err)
	}

	return out, nil
}

// PullClarifications returns clarification rows with seq > since.
func (s *Store) PullClarifications(ctx context.Context, since int64, limit int) ([]ClarificationSync, error) {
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
	defer rows.Close()

	var out []ClarificationSync

	for rows.Next() {
		var rec ClarificationSync
		if err := rows.Scan(
			&rec.ID, &rec.RunID, &rec.CaptureID, &rec.Position, &rec.Prompt, &rec.Kind, &rec.Options,
			&rec.Status, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan clarification: %w", err)
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull clarifications: %w", err)
	}

	return out, nil
}

// PullClarificationAnswers returns answer rows with seq > since.
func (s *Store) PullClarificationAnswers(ctx context.Context, since int64, limit int) ([]ClarificationAnswerSync, error) {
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
	defer rows.Close()

	var out []ClarificationAnswerSync

	for rows.Next() {
		var rec ClarificationAnswerSync
		if err := rows.Scan(
			&rec.ID, &rec.ClarificationID, &rec.OptionIDs, &rec.Value, &rec.Text, &rec.Skipped,
			&rec.AnsweredAt, &rec.ReceivedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan clarification answer: %w", err)
		}

		if rec.OptionIDs == nil {
			rec.OptionIDs = []string{}
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull clarification answers: %w", err)
	}

	return out, nil
}

// PullMemories returns memory rows with seq > since.
func (s *Store) PullMemories(ctx context.Context, since int64, limit int) ([]MemorySync, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, subject, content, tags, pinned, confirmed, source_capture_id,
		       last_used_at, use_count, client_time, created_at, updated_at, seq, deleted_at
		FROM memories
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull memories: %w", err)
	}
	defer rows.Close()

	var out []MemorySync

	for rows.Next() {
		var rec MemorySync
		if err := rows.Scan(
			&rec.ID, &rec.Subject, &rec.Content, &rec.Tags, &rec.Pinned, &rec.Confirmed, &rec.SourceCaptureID,
			&rec.LastUsedAt, &rec.UseCount, &rec.ClientTime, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan memory: %w", err)
		}

		if rec.Tags == nil {
			rec.Tags = []string{}
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull memories: %w", err)
	}

	return out, nil
}

// PullMemoryLinks returns memory link rows with seq > since.
func (s *Store) PullMemoryLinks(ctx context.Context, since int64, limit int) ([]MemoryLinkSync, error) {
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
	defer rows.Close()

	var out []MemoryLinkSync

	for rows.Next() {
		var rec MemoryLinkSync
		if err := rows.Scan(
			&rec.ID, &rec.FromID, &rec.ToID, &rec.Relation, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan memory link: %w", err)
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull memory links: %w", err)
	}

	return out, nil
}
