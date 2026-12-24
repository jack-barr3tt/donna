package sync

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/store"
)

// MemoryRecord is a memory row as returned by pull.
type MemoryRecord struct {
	Type            string     `json:"type"`
	ID              uuid.UUID  `json:"id"`
	Subject         string     `json:"subject"`
	Content         string     `json:"content"`
	Tags            []string   `json:"tags"`
	Pinned          bool       `json:"pinned"`
	Confirmed       bool       `json:"confirmed"`
	SourceCaptureID *uuid.UUID `json:"source_capture_id"`
	LastUsedAt      *time.Time `json:"last_used_at"`
	UseCount        int        `json:"use_count"`
	ClientTime      time.Time  `json:"client_time"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Seq             int64      `json:"seq"`
	DeletedAt       *time.Time `json:"deleted_at"`
}

// MemoryLinkRecord is a memory link row as returned by pull.
type MemoryLinkRecord struct {
	Type      string     `json:"type"`
	ID        uuid.UUID  `json:"id"`
	FromID    uuid.UUID  `json:"from_id"`
	ToID      uuid.UUID  `json:"to_id"`
	Relation  string     `json:"relation"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	Seq       int64      `json:"seq"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type memoryUpdatePayload struct {
	ID        uuid.UUID `json:"id"`
	Subject   *string   `json:"subject"`
	Content   *string   `json:"content"`
	Tags      *[]string `json:"tags"`
	Confirmed *bool     `json:"confirmed"`
}

type memoryPinPayload struct {
	ID     uuid.UUID `json:"id"`
	Pinned bool      `json:"pinned"`
}

type memoryDeletePayload struct {
	ID uuid.UUID `json:"id"`
}

// RegisterMemory adds memory ops and pull sources.
func RegisterMemory(r *Registry, svc *memory.Service) {
	r.RegisterOp("memory.update", memoryUpdateHandler(svc))
	r.RegisterOp("memory.pin", memoryPinHandler(svc))
	r.RegisterOp("memory.delete", memoryDeleteHandler(svc))
	r.RegisterPull(pullMemories)
	r.RegisterPull(pullMemoryLinks)
}

func memoryUpdateHandler(svc *memory.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p memoryUpdatePayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		clientTime, err := parseClientTime(op.ClientTime)
		if err != nil {
			return Rejected(ReasonValidation), nil
		}

		if _, err := svc.UpdateTx(ctx, tx, memory.UpdateInput{
			ID:         p.ID,
			Subject:    p.Subject,
			Content:    p.Content,
			Tags:       p.Tags,
			Confirmed:  p.Confirmed,
			ClientTime: clientTime,
		}); err != nil {
			return mapMemoryErr(err)
		}

		return Applied(), nil
	}
}

func memoryPinHandler(svc *memory.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p memoryPinPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		clientTime, err := parseClientTime(op.ClientTime)
		if err != nil {
			return Rejected(ReasonValidation), nil
		}

		if _, err := svc.PinTx(ctx, tx, p.ID, p.Pinned, clientTime); err != nil {
			return mapMemoryErr(err)
		}

		return Applied(), nil
	}
}

func memoryDeleteHandler(svc *memory.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p memoryDeletePayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		clientTime, err := parseClientTime(op.ClientTime)
		if err != nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.DeleteTx(ctx, tx, p.ID, clientTime); err != nil {
			return mapMemoryErr(err)
		}

		return Applied(), nil
	}
}

func mapMemoryErr(err error) (Result, error) {
	switch {
	case errors.Is(err, memory.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, memory.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}

func parseClientTime(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err == nil {
		return t.UTC(), nil
	}

	t, err = time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}

	return t.UTC(), nil
}

func pullMemories(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := store.FromTx(tx).PullMemories(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := MemoryRecord{
			Type: "memory", ID: row.ID, Subject: row.Subject, Content: row.Content, Tags: row.Tags,
			Pinned: row.Pinned, Confirmed: row.Confirmed, SourceCaptureID: row.SourceCaptureID,
			LastUsedAt: row.LastUsedAt, UseCount: row.UseCount, ClientTime: row.ClientTime,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		if rec.Tags == nil {
			rec.Tags = []string{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}

func pullMemoryLinks(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := store.FromTx(tx).PullMemoryLinks(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := MemoryLinkRecord{
			Type: "memory_link", ID: row.ID, FromID: row.FromID, ToID: row.ToID, Relation: row.Relation,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}
