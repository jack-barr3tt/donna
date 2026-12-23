package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/clarifications"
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
	rows, err := tx.Query(ctx, `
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

	var out []Record

	for rows.Next() {
		var (
			rec     ClarificationRecord
			options []byte
		)
		if err := rows.Scan(
			&rec.ID, &rec.RunID, &rec.CaptureID, &rec.Position, &rec.Prompt, &rec.Kind, &options,
			&rec.Status, &rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan clarification: %w", err)
		}

		rec.Type = "clarification"
		if len(options) > 0 && string(options) != "null" {
			rec.Options = decodeOptions(options)
		}

		if rec.Options == nil {
			rec.Options = []clarifications.Option{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull clarifications: %w", err)
	}

	return out, nil
}

func pullClarificationAnswers(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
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

	var out []Record

	for rows.Next() {
		var rec ClarificationAnswerRecord
		if err := rows.Scan(
			&rec.ID, &rec.ClarificationID, &rec.OptionIDs, &rec.Value, &rec.Text, &rec.Skipped,
			&rec.AnsweredAt, &rec.ReceivedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan clarification answer: %w", err)
		}

		rec.Type = "clarification_answer"
		if rec.OptionIDs == nil {
			rec.OptionIDs = []string{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull clarification answers: %w", err)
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
