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

// Clarification is one stored question.
type Clarification struct {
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
}

// ClarificationAnswer is one stored answer.
type ClarificationAnswer struct {
	ID              uuid.UUID
	ClarificationID uuid.UUID
	OptionIDs       []string
	Value           *string
	Text            *string
	Skipped         bool
	AnsweredAt      time.Time
	ReceivedAt      time.Time
}

const clarificationSelect = `
	SELECT id, run_id, capture_id, position, prompt, kind, options, status, created_at, updated_at
	FROM clarifications
`

// ListClarificationsByCapture returns live questions for a capture.
func (s *Store) ListClarificationsByCapture(ctx context.Context, captureID uuid.UUID) ([]Clarification, error) {
	rows, err := s.db.Query(ctx, clarificationSelect+`
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC, position ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list capture questions: %w", err)
	}

	return scanClarifications(rows, "list capture questions")
}

// ListClarificationsByRun returns live questions stored on one run.
func (s *Store) ListClarificationsByRun(ctx context.Context, runID uuid.UUID) ([]Clarification, error) {
	rows, err := s.db.Query(ctx, clarificationSelect+`
		WHERE run_id = $1 AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, runID)
	if err != nil {
		return nil, fmt.Errorf("list run questions: %w", err)
	}

	return scanClarifications(rows, "list run questions")
}

// ListCaptureNotes returns requeue notes that are not attached to a run.
func (s *Store) ListCaptureNotes(ctx context.Context, captureID uuid.UUID) ([]Clarification, error) {
	rows, err := s.db.Query(ctx, clarificationSelect+`
		WHERE capture_id = $1 AND run_id IS NULL AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list capture notes: %w", err)
	}

	return scanClarifications(rows, "list capture notes")
}

// GetClarificationForUpdate locks a live question.
func (s *Store) GetClarificationForUpdate(ctx context.Context, id uuid.UUID) (Clarification, error) {
	q, err := scanClarification(s.db.QueryRow(ctx, clarificationSelect+`
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Clarification{}, ErrNotFound
	}

	if err != nil {
		return Clarification{}, fmt.Errorf("lock clarification: %w", err)
	}

	return q, nil
}

// InsertClarification inserts a question.
func (s *Store) InsertClarification(ctx context.Context, q Clarification) error {
	var options any
	if len(q.Options) > 0 {
		options = []byte(q.Options)
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO clarifications (
			id, run_id, capture_id, position, prompt, kind, options, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, q.ID, q.RunID, q.CaptureID, q.Position, q.Prompt, q.Kind, options, q.Status)
	if err != nil {
		return fmt.Errorf("insert clarification: %w", err)
	}

	return nil
}

// UpdateClarificationStatus sets a question status.
func (s *Store) UpdateClarificationStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE clarifications SET status = $2, updated_at = now() WHERE id = $1
	`, id, status)
	if err != nil {
		return fmt.Errorf("store question status: %w", err)
	}

	return nil
}

// SupersedeOpenClarifications marks open questions on a capture as superseded.
func (s *Store) SupersedeOpenClarifications(ctx context.Context, captureID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE clarifications
		SET status = 'superseded', updated_at = now()
		WHERE capture_id = $1 AND status = 'open' AND deleted_at IS NULL
	`, captureID)
	if err != nil {
		return fmt.Errorf("supersede questions: %w", err)
	}

	return nil
}

// NextClarificationPosition returns the next position for a capture and run.
func (s *Store) NextClarificationPosition(ctx context.Context, captureID uuid.UUID, runID *uuid.UUID) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(position), -1) + 1
		FROM clarifications
		WHERE capture_id = $1 AND run_id IS NOT DISTINCT FROM $2 AND deleted_at IS NULL
	`, captureID, runID).Scan(&n); err != nil {
		return 0, fmt.Errorf("next question position: %w", err)
	}

	return n, nil
}

// CountOpenClarifications counts open questions for a capture and run.
func (s *Store) CountOpenClarifications(ctx context.Context, captureID uuid.UUID, runID *uuid.UUID) (int, error) {
	var open int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM clarifications
		WHERE capture_id = $1 AND run_id IS NOT DISTINCT FROM $2
		  AND status = 'open' AND deleted_at IS NULL
	`, captureID, runID).Scan(&open); err != nil {
		return 0, fmt.Errorf("count open questions: %w", err)
	}

	return open, nil
}

// ListWinningAnswers returns the first answer received for each question.
func (s *Store) ListWinningAnswers(ctx context.Context, ids []uuid.UUID) ([]ClarificationAnswer, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT ON (clarification_id)
		       id, clarification_id, option_ids, value, text, skipped, answered_at, received_at
		FROM clarification_answers
		WHERE clarification_id = ANY($1) AND deleted_at IS NULL
		ORDER BY clarification_id, received_at ASC, id ASC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list answers: %w", err)
	}
	defer rows.Close()

	var out []ClarificationAnswer

	for rows.Next() {
		var answer ClarificationAnswer
		if err := rows.Scan(
			&answer.ID, &answer.ClarificationID, &answer.OptionIDs, &answer.Value, &answer.Text,
			&answer.Skipped, &answer.AnsweredAt, &answer.ReceivedAt,
		); err != nil {
			return nil, fmt.Errorf("scan answer: %w", err)
		}

		if answer.OptionIDs == nil {
			answer.OptionIDs = []string{}
		}

		out = append(out, answer)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list answers: %w", err)
	}

	return out, nil
}

// InsertClarificationAnswer inserts an answer.
func (s *Store) InsertClarificationAnswer(ctx context.Context, answer ClarificationAnswer) error {
	optionIDs := answer.OptionIDs
	if optionIDs == nil {
		optionIDs = []string{}
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO clarification_answers (
			id, clarification_id, option_ids, value, text, skipped, answered_at, received_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, answer.ID, answer.ClarificationID, optionIDs, answer.Value, answer.Text,
		answer.Skipped, answer.AnsweredAt, answer.ReceivedAt)
	if err != nil {
		return fmt.Errorf("insert clarification answer: %w", err)
	}

	return nil
}

// ClarificationAnswerExists reports whether an answer id is already stored.
func (s *Store) ClarificationAnswerExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var n int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM clarification_answers WHERE id = $1`, id).Scan(&n); err != nil {
		return false, fmt.Errorf("lookup answer: %w", err)
	}

	return n > 0, nil
}

// LockCaptureStatus locks a live capture and returns its status.
func (s *Store) LockCaptureStatus(ctx context.Context, id uuid.UUID) (string, error) {
	var status string

	err := s.db.QueryRow(ctx, `
		SELECT status FROM captures WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
	`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("lock capture: %w", err)
	}

	return status, nil
}

func scanClarification(row rowScanner) (Clarification, error) {
	var q Clarification

	err := row.Scan(
		&q.ID, &q.RunID, &q.CaptureID, &q.Position,
		&q.Prompt, &q.Kind, &q.Options, &q.Status,
		&q.CreatedAt, &q.UpdatedAt,
	)

	return q, err
}

func scanClarifications(rows pgx.Rows, op string) ([]Clarification, error) {
	defer rows.Close()

	var out []Clarification

	for rows.Next() {
		q, err := scanClarification(rows)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}

		out = append(out, q)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	if out == nil {
		out = []Clarification{}
	}

	return out, nil
}
