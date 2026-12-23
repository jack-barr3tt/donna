package clarifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/captures"
)

// AnswerTx stores an answer. The first answer received wins. When every
// question of the round is answered or skipped, the capture is queued and a
// run with trigger answer is enqueued.
func (s *Service) AnswerTx(ctx context.Context, tx pgx.Tx, in AnswerInput) error {
	if in.ID == uuid.Nil || in.ClarificationID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalid)
	}

	in.Text = strings.TrimSpace(in.Text)
	in.Value = strings.TrimSpace(in.Value)
	in.OptionIDs = trimIDs(in.OptionIDs)

	if !in.Skipped && len(in.OptionIDs) == 0 && in.Value == "" && in.Text == "" {
		return fmt.Errorf("%w: answer is empty", ErrInvalid)
	}

	question, err := lockQuestion(ctx, tx, in.ClarificationID)
	if err != nil {
		return err
	}

	cap, err := lockCapture(ctx, tx, question.CaptureID)
	if err != nil {
		return err
	}

	if existing, err := answerExists(ctx, tx, in.ID); err != nil {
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

	if err := insertAnswer(ctx, tx, Answer{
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

	if _, err := tx.Exec(ctx, `
		UPDATE clarifications SET status = $2, updated_at = now() WHERE id = $1
	`, question.ID, next); err != nil {
		return fmt.Errorf("store question status: %w", err)
	}

	return s.resumeIfComplete(ctx, tx, question, cap.ID)
}

func (s *Service) resumeIfComplete(ctx context.Context, tx pgx.Tx, question Question, captureID uuid.UUID) error {
	var open int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM clarifications
		WHERE capture_id = $1 AND run_id IS NOT DISTINCT FROM $2
		  AND status = $3 AND deleted_at IS NULL
	`, captureID, question.RunID, statusOpen).Scan(&open); err != nil {
		return fmt.Errorf("count open questions: %w", err)
	}

	if open > 0 {
		return nil
	}

	if err := s.captures.TransitionTx(ctx, tx, captureID, captures.StatusQueued, nil); err != nil {
		return err
	}

	return s.captures.EnqueueAgentTx(ctx, tx, captureID, "answer")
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

func lockQuestion(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Question, error) {
	var (
		question Question
		options  []byte
	)

	err := tx.QueryRow(ctx, `
		SELECT id, run_id, capture_id, position, prompt, kind, options, status, created_at, updated_at
		FROM clarifications
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id).Scan(
		&question.ID, &question.RunID, &question.CaptureID, &question.Position,
		&question.Prompt, &question.Kind, &options, &question.Status,
		&question.CreatedAt, &question.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Question{}, ErrNotFound
	}

	if err != nil {
		return Question{}, fmt.Errorf("lock clarification: %w", err)
	}

	if len(options) > 0 && string(options) != "null" {
		if err := json.Unmarshal(options, &question.Options); err != nil {
			return Question{}, fmt.Errorf("decode question options: %w", err)
		}
	}

	return question, nil
}

func lockCapture(ctx context.Context, tx pgx.Tx, id uuid.UUID) (captures.Capture, error) {
	var (
		cap    captures.Capture
		status string
	)

	err := tx.QueryRow(ctx, `
		SELECT id, status FROM captures WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
	`, id).Scan(&cap.ID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return captures.Capture{}, captures.ErrNotFound
	}

	if err != nil {
		return captures.Capture{}, fmt.Errorf("lock capture: %w", err)
	}

	cap.Status = captures.Status(status)

	return cap, nil
}

func answerExists(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM clarification_answers WHERE id = $1`, id).Scan(&n); err != nil {
		return false, fmt.Errorf("lookup answer: %w", err)
	}

	return n > 0, nil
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
