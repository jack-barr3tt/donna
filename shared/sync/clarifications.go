package sync

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/store"
)

// ClarificationRecord is a clarification row as returned by pull.
type ClarificationRecord struct {
	Type      string                  `json:"type"`
	ID        uuid.UUID               `json:"id"`
	RunID     *uuid.UUID              `json:"run_id"`
	CaptureID uuid.UUID               `json:"capture_id"`
	Position  int                     `json:"position"`
	Prompt    string                  `json:"prompt"`
	Kind      string                  `json:"kind"`
	Options   []clarifications.Option `json:"options"`
	Status    string                  `json:"status"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
	Seq       int64                   `json:"seq"`
	DeletedAt *time.Time              `json:"deleted_at"`
}

// ClarificationAnswerRecord is a clarification answer row as returned by pull.
type ClarificationAnswerRecord struct {
	Type            string     `json:"type"`
	ID              uuid.UUID  `json:"id"`
	ClarificationID uuid.UUID  `json:"clarification_id"`
	OptionIDs       []string   `json:"option_ids"`
	Value           *string    `json:"value"`
	Text            *string    `json:"text"`
	Skipped         bool       `json:"skipped"`
	AnsweredAt      time.Time  `json:"answered_at"`
	ReceivedAt      time.Time  `json:"received_at"`
	Seq             int64      `json:"seq"`
	DeletedAt       *time.Time `json:"deleted_at"`
}

type answerPayload struct {
	ID              uuid.UUID `json:"id"`
	ClarificationID uuid.UUID `json:"clarification_id"`
	OptionIDs       []string  `json:"option_ids"`
	Value           string    `json:"value"`
	Text            string    `json:"text"`
	Skipped         bool      `json:"skipped"`
	AnsweredAt      time.Time `json:"answered_at"`
}

// RegisterClarifications adds answer and requeue ops and pull sources.
func RegisterClarifications(r *Registry, svc *clarifications.Service) {
	r.RegisterOp("clarification.answer", answerHandler(svc))
	r.RegisterOp("capture.requeue", requeueNoteHandler(svc))
	r.RegisterPull(pullClarifications)
	r.RegisterPull(pullClarificationAnswers)
}

func answerHandler(svc *clarifications.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p answerPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil || p.ClarificationID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.AnswerTx(ctx, tx, clarifications.AnswerInput{
			ID:              p.ID,
			ClarificationID: p.ClarificationID,
			OptionIDs:       p.OptionIDs,
			Value:           p.Value,
			Text:            p.Text,
			Skipped:         p.Skipped,
			AnsweredAt:      p.AnsweredAt,
		}); err != nil {
			return mapClarificationErr(err)
		}

		return Applied(), nil
	}
}

func requeueNoteHandler(svc *clarifications.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p requeuePayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.RequeueTx(ctx, tx, p.ID, p.Note); err != nil {
			return mapCaptureErr(err)
		}

		return Applied(), nil
	}
}

func mapClarificationErr(err error) (Result, error) {
	switch {
	case errors.Is(err, clarifications.ErrNotFound), errors.Is(err, captures.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, clarifications.ErrInvalidState), errors.Is(err, captures.ErrIllegalTransition):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, clarifications.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}

func pullClarifications(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := store.FromTx(tx).PullClarifications(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := ClarificationRecord{
			Type: "clarification", ID: row.ID, RunID: row.RunID, CaptureID: row.CaptureID,
			Position: row.Position, Prompt: row.Prompt, Kind: row.Kind, Status: row.Status,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		if len(row.Options) > 0 && string(row.Options) != "null" {
			rec.Options = decodeOptions(row.Options)
		}

		if rec.Options == nil {
			rec.Options = []clarifications.Option{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}

func pullClarificationAnswers(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := store.FromTx(tx).PullClarificationAnswers(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := ClarificationAnswerRecord{
			Type: "clarification_answer", ID: row.ID, ClarificationID: row.ClarificationID,
			OptionIDs: row.OptionIDs, Value: row.Value, Text: row.Text, Skipped: row.Skipped,
			AnsweredAt: row.AnsweredAt, ReceivedAt: row.ReceivedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		if rec.OptionIDs == nil {
			rec.OptionIDs = []string{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}

func decodeOptions(raw []byte) []clarifications.Option {
	var out []clarifications.Option
	if err := json.Unmarshal(raw, &out); err != nil {
		return []clarifications.Option{}
	}

	if out == nil {
		return []clarifications.Option{}
	}

	return out
}
