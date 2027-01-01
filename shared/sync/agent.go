package sync

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
)

// PlanRecord is a plan row as returned by pull, including tombstones.
type PlanRecord struct {
	Type      string     `json:"type"`
	ID        uuid.UUID  `json:"id"`
	MessageID uuid.UUID  `json:"message_id"`
	ThreadID  uuid.UUID  `json:"thread_id"`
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
	ThreadID     uuid.UUID      `json:"thread_id"`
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

// RegisterAgent adds pull sources for plans and tool calls.
func RegisterAgent(r *Registry) {
	r.RegisterPull(pullPlans)
	r.RegisterPull(pullToolCalls)
}

func pullPlans(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullPlans(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := PlanRecord{
			Type: "plan", ID: row.ID, MessageID: row.MessageID, ThreadID: row.ThreadID,
			Summary: row.Summary, Status: row.Status, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}

func pullToolCalls(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullToolCalls(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := ToolCallRecord{
			Type: "tool_call", ID: row.ID, PlanID: row.PlanID, ThreadID: row.ThreadID, Position: row.Position,
			Server: row.Server, Tool: row.Tool, Arguments: decodeObject(row.Arguments), Summary: row.Summary,
			Status: row.Status, DecidedBy: row.DecidedBy, RejectReason: row.RejectReason, Result: row.Result,
			Error: row.Error, DecidedAt: row.DecidedAt, ExecutedAt: row.ExecutedAt,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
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
