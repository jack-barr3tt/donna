package clarifications

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/store"
)

// Answer stores an answer. The first answer received wins. When every
// question of the round is answered or skipped, the capture is queued and a
// run with trigger answer is enqueued.
func (s *Service) Answer(ctx context.Context, in AnswerInput) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.answer(ctx, in)
	})
}

func (s *Service) answer(ctx context.Context, in AnswerInput) error {
	if in.ID == uuid.Nil || in.ClarificationID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalid)
	}

	in.Text = strings.TrimSpace(in.Text)
	in.Value = strings.TrimSpace(in.Value)
	in.OptionIDs = trimIDs(in.OptionIDs)

	if !in.Skipped && len(in.OptionIDs) == 0 && in.Value == "" && in.Text == "" {
		return fmt.Errorf("%w: answer is empty", ErrInvalid)
	}

	question, err := lockQuestion(ctx, s.db, in.ClarificationID)
	if err != nil {
		return err
	}

	cap, err := lockCapture(ctx, s.db, question.CaptureID)
	if err != nil {
		return err
	}

	if existing, err := s.db.ClarificationAnswerExists(ctx, in.ID); err != nil {
		return err
	} else if existing {
		return nil
	}

	if question.Status == statusSuperseded || cap.Status != captures.StatusClarifying {
		return ErrInvalidState
	}

	if err := validateAnswer(question, in); err != nil {
		return err
	}

	answeredAt := in.AnsweredAt
	if answeredAt.IsZero() {
		answeredAt = time.Now().UTC()
	}

	var value, text *string
	if in.Value != "" {
		value = &in.Value
	}

	if in.Text != "" {
		text = &in.Text
	}

	if err := insertAnswer(ctx, s.db, Answer{
		ID:              in.ID,
		ClarificationID: in.ClarificationID,
		OptionIDs:       in.OptionIDs,
		Value:           value,
		Text:            text,
		Skipped:         in.Skipped,
		AnsweredAt:      answeredAt,
		ReceivedAt:      time.Now().UTC(),
	}); err != nil {
		return err
	}

	if question.Status != statusOpen {
		return nil
	}

	next := statusAnswered
	if in.Skipped {
		next = statusSkipped
	}

	if err := s.db.UpdateClarificationStatus(ctx, question.ID, next); err != nil {
		return err
	}

	return s.resumeIfComplete(ctx, question, cap.ID)
}

func (s *Service) resumeIfComplete(ctx context.Context, question Question, captureID uuid.UUID) error {
	open, err := s.db.CountOpenClarifications(ctx, captureID, question.RunID)
	if err != nil {
		return err
	}

	if open > 0 {
		return nil
	}

	if err := s.captures.Transition(ctx, captureID, captures.StatusQueued, nil); err != nil {
		return err
	}

	return s.captures.EnqueueAgent(ctx, captureID, "answer")
}

func validateAnswer(question Question, in AnswerInput) error {
	if in.Skipped {
		return nil
	}

	if len(in.OptionIDs) == 0 {
		return nil
	}

	allowed := make(map[string]bool, len(question.Options))
	for _, option := range question.Options {
		allowed[option.ID] = true
	}

	if question.Kind == kindConfirm && len(allowed) == 0 {
		allowed["yes"] = true
		allowed["no"] = true
	}

	for _, id := range in.OptionIDs {
		if !allowed[id] {
			return fmt.Errorf("%w: unknown option %s", ErrInvalid, id)
		}
	}

	if question.Kind == kindSingle || question.Kind == kindConfirm {
		if len(in.OptionIDs) > 1 {
			return fmt.Errorf("%w: one option is allowed", ErrInvalid)
		}
	}

	return nil
}

func lockQuestion(ctx context.Context, st *store.Store, id uuid.UUID) (Question, error) {
	row, err := st.GetClarificationForUpdate(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Question{}, ErrNotFound
	}

	if err != nil {
		return Question{}, err
	}

	return fromStoreQuestion(row)
}

func lockCapture(ctx context.Context, st *store.Store, id uuid.UUID) (captures.Capture, error) {
	status, err := st.LockCaptureStatus(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return captures.Capture{}, captures.ErrNotFound
	}

	if err != nil {
		return captures.Capture{}, err
	}

	return captures.Capture{ID: id, Status: captures.Status(status)}, nil
}

func trimIDs(ids []string) []string {
	var out []string

	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" {
			out = append(out, id)
		}
	}

	return out
}
