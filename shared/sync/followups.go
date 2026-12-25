package sync

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/followups"
	"github.com/jack-barr3tt/donna/shared/store"
)

// FollowupRecord is a follow-up row as returned by pull.
type FollowupRecord struct {
	Type            string     `json:"type"`
	ID              uuid.UUID  `json:"id"`
	ParentCaptureID uuid.UUID  `json:"parent_capture_id"`
	CallID          uuid.UUID  `json:"call_id"`
	RunAt           time.Time  `json:"run_at"`
	Instruction     string     `json:"instruction"`
	ChainDepth      int        `json:"chain_depth"`
	Status          string     `json:"status"`
	CaptureID       *uuid.UUID `json:"capture_id"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Seq             int64      `json:"seq"`
	DeletedAt       *time.Time `json:"deleted_at"`
}

type followupCancelPayload struct {
	ID uuid.UUID `json:"id"`
}

// RegisterFollowups adds the cancel op and pull source.
func RegisterFollowups(r *Registry, svc *followups.Service) {
	r.RegisterOp("followup.cancel", followupCancelHandler(svc))
	r.RegisterPull(pullFollowups)
}

func followupCancelHandler(svc *followups.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p followupCancelPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.CancelTx(ctx, tx, p.ID); err != nil {
			return mapFollowupErr(err)
		}

		return Applied(), nil
	}
}

func mapFollowupErr(err error) (Result, error) {
	switch {
	case errors.Is(err, followups.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, followups.ErrInvalidState):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, followups.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}

func pullFollowups(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := store.FromTx(tx).PullFollowups(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := FollowupRecord{
			Type: "followup", ID: row.ID, ParentCaptureID: row.ParentCaptureID, CallID: row.CallID,
			RunAt: row.RunAt, Instruction: row.Instruction, ChainDepth: row.ChainDepth, Status: row.Status,
			CaptureID: row.CaptureID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq,
			DeletedAt: row.DeletedAt,
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}
