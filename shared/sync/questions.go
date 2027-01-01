package sync

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

// QuestionRecord is a question row as returned by pull.
type QuestionRecord struct {
	Type      string             `json:"type"`
	ID        uuid.UUID          `json:"id"`
	RunID     *uuid.UUID         `json:"run_id"`
	MessageID uuid.UUID          `json:"message_id"`
	ThreadID  uuid.UUID          `json:"thread_id"`
	Position  int                `json:"position"`
	Prompt    string             `json:"prompt"`
	Kind      string             `json:"kind"`
	Options   []questions.Option `json:"options"`
	Status    string             `json:"status"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
	Seq       int64              `json:"seq"`
	DeletedAt *time.Time         `json:"deleted_at"`
}

// QuestionAnswerRecord is a question answer row as returned by pull.
type QuestionAnswerRecord struct {
	Type       string     `json:"type"`
	ID         uuid.UUID  `json:"id"`
	QuestionID uuid.UUID  `json:"question_id"`
	OptionIDs  []string   `json:"option_ids"`
	Value      *string    `json:"value"`
	Text       *string    `json:"text"`
	Skipped    bool       `json:"skipped"`
	AnsweredAt time.Time  `json:"answered_at"`
	ReceivedAt time.Time  `json:"received_at"`
	Seq        int64      `json:"seq"`
	DeletedAt  *time.Time `json:"deleted_at"`
}

type answerPayload struct {
	ID         uuid.UUID `json:"id"`
	QuestionID uuid.UUID `json:"question_id"`
	OptionIDs  []string  `json:"option_ids"`
	Value      string    `json:"value"`
	Text       string    `json:"text"`
	Skipped    bool      `json:"skipped"`
	AnsweredAt time.Time `json:"answered_at"`
}

// RegisterQuestions adds answer and reply ops and pull sources.
func RegisterQuestions(r *Registry, svc *questions.Service) {
	r.RegisterOp("question.answer", answerHandler(svc))
	r.RegisterOp("thread.reply", replyNoteHandler(svc))
	r.RegisterPull(pullQuestions)
	r.RegisterPull(pullQuestionAnswers)
}

func answerHandler(svc *questions.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p answerPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil || p.QuestionID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Answer(ctx, questions.AnswerInput{
			ID:         p.ID,
			QuestionID: p.QuestionID,
			OptionIDs:  p.OptionIDs,
			Value:      p.Value,
			Text:       p.Text,
			Skipped:    p.Skipped,
			AnsweredAt: p.AnsweredAt,
		}); err != nil {
			return mapQuestionErr(err)
		}

		return Applied(), nil
	}
}

func replyNoteHandler(svc *questions.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p replyPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Reply(ctx, p.ID, p.Note); err != nil {
			return mapThreadErr(err)
		}

		return Applied(), nil
	}
}

func mapQuestionErr(err error) (Result, error) {
	switch {
	case errors.Is(err, questions.ErrNotFound), errors.Is(err, threads.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, questions.ErrInvalidState), errors.Is(err, threads.ErrIllegalTransition):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, questions.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}

func pullQuestions(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullQuestions(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := QuestionRecord{
			Type: "question", ID: row.ID, RunID: row.RunID, MessageID: row.MessageID, ThreadID: row.ThreadID,
			Position: row.Position, Prompt: row.Prompt, Kind: row.Kind, Status: row.Status,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		if len(row.Options) > 0 && string(row.Options) != "null" {
			rec.Options = decodeOptions(row.Options)
		}

		if rec.Options == nil {
			rec.Options = []questions.Option{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}

func pullQuestionAnswers(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullQuestionAnswers(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := QuestionAnswerRecord{
			Type: "question_answer", ID: row.ID, QuestionID: row.QuestionID,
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

func decodeOptions(raw []byte) []questions.Option {
	var out []questions.Option
	if err := json.Unmarshal(raw, &out); err != nil {
		return []questions.Option{}
	}

	if out == nil {
		return []questions.Option{}
	}

	return out
}
