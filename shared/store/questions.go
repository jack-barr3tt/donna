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

// Question is one stored question.
type Question struct {
	ID        uuid.UUID
	RunID     *uuid.UUID
	MessageID uuid.UUID
	ThreadID  uuid.UUID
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

// QuestionAnswer is one stored answer.
type QuestionAnswer struct {
	ID         uuid.UUID
	QuestionID uuid.UUID
	OptionIDs  []string
	Value      *string
	Text       *string
	Skipped    bool
	AnsweredAt time.Time
	ReceivedAt time.Time
	Seq        int64
	DeletedAt  *time.Time
}

const questionSelect = `
	SELECT id, run_id, message_id, thread_id, position, prompt, kind, options, status, created_at, updated_at
	FROM questions
`

// ListQuestionsByThread returns live questions for a thread.
func (s *Store) ListQuestionsByThread(ctx context.Context, threadID uuid.UUID) ([]Question, error) {
	rows, err := s.db.Query(ctx, questionSelect+`
		WHERE thread_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC, position ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list thread questions: %w", err)
	}

	return collect(rows, "list thread questions", scanQuestion)
}

// ListQuestionsByRun returns live questions stored on one run.
func (s *Store) ListQuestionsByRun(ctx context.Context, runID uuid.UUID) ([]Question, error) {
	rows, err := s.db.Query(ctx, questionSelect+`
		WHERE run_id = $1 AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, runID)
	if err != nil {
		return nil, fmt.Errorf("list run questions: %w", err)
	}

	return collect(rows, "list run questions", scanQuestion)
}

// ListThreadNotes returns replies that are not attached to a run.
func (s *Store) ListThreadNotes(ctx context.Context, threadID uuid.UUID) ([]Question, error) {
	rows, err := s.db.Query(ctx, questionSelect+`
		WHERE thread_id = $1 AND run_id IS NULL AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list thread notes: %w", err)
	}

	return collect(rows, "list thread notes", scanQuestion)
}

// GetQuestionForUpdate locks a live question.
func (s *Store) GetQuestionForUpdate(ctx context.Context, id uuid.UUID) (Question, error) {
	q, err := scanQuestion(s.db.QueryRow(ctx, questionSelect+`
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Question{}, ErrNotFound
	}

	if err != nil {
		return Question{}, fmt.Errorf("lock question: %w", err)
	}

	return q, nil
}

// InsertQuestion inserts a question.
func (s *Store) InsertQuestion(ctx context.Context, q Question) error {
	var options any
	if len(q.Options) > 0 {
		options = []byte(q.Options)
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO questions (
			id, run_id, message_id, thread_id, position, prompt, kind, options, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, q.ID, q.RunID, q.MessageID, q.ThreadID, q.Position, q.Prompt, q.Kind, options, q.Status)
	if err != nil {
		return fmt.Errorf("insert question: %w", err)
	}

	return nil
}

// UpdateQuestionStatus sets a question status.
func (s *Store) UpdateQuestionStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE questions SET status = $2, updated_at = now() WHERE id = $1
	`, id, status)
	if err != nil {
		return fmt.Errorf("store question status: %w", err)
	}

	return nil
}

// SupersedeOpenQuestions marks open questions on a thread as superseded.
func (s *Store) SupersedeOpenQuestions(ctx context.Context, threadID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE questions
		SET status = 'superseded', updated_at = now()
		WHERE thread_id = $1 AND status = 'open' AND deleted_at IS NULL
	`, threadID)
	if err != nil {
		return fmt.Errorf("supersede questions: %w", err)
	}

	return nil
}

// NextQuestionPosition returns the next position for a thread and run.
func (s *Store) NextQuestionPosition(ctx context.Context, threadID uuid.UUID, runID *uuid.UUID) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(position), -1) + 1
		FROM questions
		WHERE thread_id = $1 AND run_id IS NOT DISTINCT FROM $2 AND deleted_at IS NULL
	`, threadID, runID).Scan(&n); err != nil {
		return 0, fmt.Errorf("next question position: %w", err)
	}

	return n, nil
}

// CountOpenQuestions counts open questions for a thread and run.
func (s *Store) CountOpenQuestions(ctx context.Context, threadID uuid.UUID, runID *uuid.UUID) (int, error) {
	var open int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM questions
		WHERE thread_id = $1 AND run_id IS NOT DISTINCT FROM $2
		  AND status = 'open' AND deleted_at IS NULL
	`, threadID, runID).Scan(&open); err != nil {
		return 0, fmt.Errorf("count open questions: %w", err)
	}

	return open, nil
}

// ListWinningAnswers returns the first answer received for each question.
func (s *Store) ListWinningAnswers(ctx context.Context, ids []uuid.UUID) ([]QuestionAnswer, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT ON (question_id)
		       id, question_id, option_ids, value, text, skipped, answered_at, received_at
		FROM question_answers
		WHERE question_id = ANY($1) AND deleted_at IS NULL
		ORDER BY question_id, received_at ASC, id ASC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list answers: %w", err)
	}

	return collectScan(rows, "list answers", func(answer *QuestionAnswer) []any {
		return []any{
			&answer.ID, &answer.QuestionID, &answer.OptionIDs, &answer.Value, &answer.Text,
			&answer.Skipped, &answer.AnsweredAt, &answer.ReceivedAt,
		}
	}, func(answer *QuestionAnswer) {
		if answer.OptionIDs == nil {
			answer.OptionIDs = []string{}
		}
	})
}

// InsertQuestionAnswer inserts an answer.
func (s *Store) InsertQuestionAnswer(ctx context.Context, answer QuestionAnswer) error {
	optionIDs := answer.OptionIDs
	if optionIDs == nil {
		optionIDs = []string{}
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO question_answers (
			id, question_id, option_ids, value, text, skipped, answered_at, received_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, answer.ID, answer.QuestionID, optionIDs, answer.Value, answer.Text,
		answer.Skipped, answer.AnsweredAt, answer.ReceivedAt)
	if err != nil {
		return fmt.Errorf("insert question answer: %w", err)
	}

	return nil
}

// QuestionAnswerExists reports whether an answer id is already stored.
func (s *Store) QuestionAnswerExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var n int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM question_answers WHERE id = $1`, id).Scan(&n); err != nil {
		return false, fmt.Errorf("lookup answer: %w", err)
	}

	return n > 0, nil
}

// LockThreadStatus locks a live thread and returns its status.
func (s *Store) LockThreadStatus(ctx context.Context, id uuid.UUID) (string, error) {
	var status string

	err := s.db.QueryRow(ctx, `
		SELECT status FROM threads WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
	`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("lock thread: %w", err)
	}

	return status, nil
}

func scanQuestion(row rowScanner) (Question, error) {
	var q Question

	err := row.Scan(
		&q.ID, &q.RunID, &q.MessageID, &q.ThreadID, &q.Position,
		&q.Prompt, &q.Kind, &q.Options, &q.Status,
		&q.CreatedAt, &q.UpdatedAt,
	)

	return q, err
}
