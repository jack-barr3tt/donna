// Package clarifications owns questions and answers (spec §8.10).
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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/agentcontract"
	"github.com/jack-barr3tt/donna/backend/captures"
)

const (
	kindSingle   = "single_choice"
	kindMulti    = "multi_choice"
	kindDate     = "date"
	kindDateTime = "datetime"
	kindConfirm  = "confirm"
	kindFreeText = "free_text"

	statusOpen       = "open"
	statusAnswered   = "answered"
	statusSkipped    = "skipped"
	statusSuperseded = "superseded"

	promptAnythingElse = "Anything else?"
	promptRequeueNote  = "Requeue note"
)

var (
	// ErrNotFound is returned when the clarification does not exist.
	ErrNotFound = errors.New("clarification not found")
	// ErrInvalidState is returned when a question cannot be answered.
	ErrInvalidState = errors.New("invalid clarification state")
	// ErrInvalid is returned for a malformed answer.
	ErrInvalid = errors.New("invalid answer")
)

// Option is one choice on a question.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

// Question is one stored clarification.
type Question struct {
	ID        uuid.UUID
	RunID     *uuid.UUID
	CaptureID uuid.UUID
	Position  int
	Prompt    string
	Kind      string
	Options   []Option
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
	Answer    *Answer
}

// Answer is one stored clarification answer.
type Answer struct {
	ID              uuid.UUID
	ClarificationID uuid.UUID
	OptionIDs       []string
	Value           *string
	Text            *string
	Skipped         bool
	AnsweredAt      time.Time
	ReceivedAt      time.Time
}

// AnswerInput is one clarification.answer payload.
type AnswerInput struct {
	ID              uuid.UUID
	ClarificationID uuid.UUID
	OptionIDs       []string
	Value           string
	Text            string
	Skipped         bool
	AnsweredAt      time.Time
}

// Service reads and writes clarifications and answers.
type Service struct {
	pool     *pgxpool.Pool
	captures *captures.Service
}

// New returns a clarifications service.
func New(pool *pgxpool.Pool, svc *captures.Service) *Service {
	return &Service{pool: pool, captures: svc}
}

// StoreQuestionsTx inserts the agent's questions, then a synthetic "Anything else?"
// question, on tx.
func (s *Service) StoreQuestionsTx(ctx context.Context, tx pgx.Tx, runID, captureID uuid.UUID, questions []agentcontract.ProposedQuestion) error {
	for i, question := range questions {
		if err := insertQuestion(ctx, tx, Question{
			ID:        uuid.New(),
			RunID:     &runID,
			CaptureID: captureID,
			Position:  i,
			Prompt:    question.Prompt,
			Kind:      question.Kind,
			Options:   toOptions(question.Options),
			Status:    statusOpen,
		}); err != nil {
			return err
		}
	}

	return insertQuestion(ctx, tx, Question{
		ID:        uuid.New(),
		RunID:     &runID,
		CaptureID: captureID,
		Position:  len(questions),
		Prompt:    promptAnythingElse,
		Kind:      kindFreeText,
		Status:    statusOpen,
	})
}

// StoreRequeueNoteTx stores note as an answered synthetic free-text question.
func (s *Service) StoreRequeueNoteTx(ctx context.Context, tx pgx.Tx, captureID uuid.UUID, note string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		return nil
	}

	runID, err := latestRunID(ctx, tx, captureID)
	if err != nil {
		return err
	}

	position, err := nextPosition(ctx, tx, captureID, runID)
	if err != nil {
		return err
	}

	questionID := uuid.New()
	if err := insertQuestion(ctx, tx, Question{
		ID:        questionID,
		RunID:     runID,
		CaptureID: captureID,
		Position:  position,
		Prompt:    promptRequeueNote,
		Kind:      kindFreeText,
		Status:    statusAnswered,
	}); err != nil {
		return err
	}

	now := time.Now().UTC()

	return insertAnswer(ctx, tx, Answer{
		ID:              uuid.New(),
		ClarificationID: questionID,
		Text:            &note,
		AnsweredAt:      now,
		ReceivedAt:      now,
	})
}

// RequeueTx continues a capture and stores an optional note as a synthetic answer.
func (s *Service) RequeueTx(ctx context.Context, tx pgx.Tx, captureID uuid.UUID, note string) error {
	if err := s.captures.RequeueTx(ctx, tx, captureID, note); err != nil {
		return err
	}

	return s.StoreRequeueNoteTx(ctx, tx, captureID, note)
}

// Requeue continues a capture and stores an optional note as a synthetic answer.
func (s *Service) Requeue(ctx context.Context, captureID uuid.UUID, note string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin requeue: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.RequeueTx(ctx, tx, captureID, note); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit requeue: %w", err)
	}

	return nil
}

// SupersedeOpenTx marks open questions on a capture as superseded.
func (s *Service) SupersedeOpenTx(ctx context.Context, tx pgx.Tx, captureID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
		UPDATE clarifications
		SET status = $2, updated_at = now()
		WHERE capture_id = $1 AND status = $3 AND deleted_at IS NULL
	`, captureID, statusSuperseded, statusOpen); err != nil {
		return fmt.Errorf("supersede questions: %w", err)
	}

	return nil
}

// ByCapture returns questions for a capture, oldest first, with the winning answer.
func (s *Service) ByCapture(ctx context.Context, captureID uuid.UUID) ([]Question, error) {
	return s.byCapture(ctx, s.pool, captureID)
}

// ByRun returns questions stored on one run.
func (s *Service) ByRun(ctx context.Context, runID uuid.UUID) ([]Question, error) {
	rows, err := s.pool.Query(ctx, questionSelect+`
		WHERE run_id = $1 AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, runID)
	if err != nil {
		return nil, fmt.Errorf("list run questions: %w", err)
	}
	defer rows.Close()

	questions, err := scanQuestions(rows)
	if err != nil {
		return nil, err
	}

	return s.attachAnswers(ctx, s.pool, questions)
}

// CaptureNotes returns requeue notes that are not attached to a run.
func (s *Service) CaptureNotes(ctx context.Context, captureID uuid.UUID) ([]Question, error) {
	rows, err := s.pool.Query(ctx, questionSelect+`
		WHERE capture_id = $1 AND run_id IS NULL AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list capture notes: %w", err)
	}
	defer rows.Close()

	questions, err := scanQuestions(rows)
	if err != nil {
		return nil, err
	}

	return s.attachAnswers(ctx, s.pool, questions)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

const questionSelect = `
	SELECT id, run_id, capture_id, position, prompt, kind, options, status, created_at, updated_at
	FROM clarifications
`

func (s *Service) byCapture(ctx context.Context, q querier, captureID uuid.UUID) ([]Question, error) {
	rows, err := q.Query(ctx, questionSelect+`
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC, position ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list capture questions: %w", err)
	}
	defer rows.Close()

	questions, err := scanQuestions(rows)
	if err != nil {
		return nil, err
	}

	return s.attachAnswers(ctx, q, questions)
}

func scanQuestions(rows pgx.Rows) ([]Question, error) {
	var out []Question

	for rows.Next() {
		var (
			question Question
			options  []byte
		)
		if err := rows.Scan(
			&question.ID, &question.RunID, &question.CaptureID, &question.Position,
			&question.Prompt, &question.Kind, &options, &question.Status,
			&question.CreatedAt, &question.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan question: %w", err)
		}

		if len(options) > 0 && string(options) != "null" {
			if err := json.Unmarshal(options, &question.Options); err != nil {
				return nil, fmt.Errorf("decode question options: %w", err)
			}
		}

		out = append(out, question)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list questions: %w", err)
	}

	if out == nil {
		out = []Question{}
	}

	return out, nil
}

func (s *Service) attachAnswers(ctx context.Context, q querier, questions []Question) ([]Question, error) {
	if len(questions) == 0 {
		return questions, nil
	}

	ids := make([]uuid.UUID, 0, len(questions))
	for _, question := range questions {
		ids = append(ids, question.ID)
	}

	rows, err := q.Query(ctx, `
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

	byQuestion := make(map[uuid.UUID]Answer)

	for rows.Next() {
		var answer Answer
		if err := rows.Scan(
			&answer.ID, &answer.ClarificationID, &answer.OptionIDs, &answer.Value, &answer.Text,
			&answer.Skipped, &answer.AnsweredAt, &answer.ReceivedAt,
		); err != nil {
			return nil, fmt.Errorf("scan answer: %w", err)
		}

		if answer.OptionIDs == nil {
			answer.OptionIDs = []string{}
		}

		byQuestion[answer.ClarificationID] = answer
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list answers: %w", err)
	}

	for i, question := range questions {
		if answer, ok := byQuestion[question.ID]; ok {
			copied := answer
			questions[i].Answer = &copied
		}
	}

	return questions, nil
}

func insertQuestion(ctx context.Context, tx pgx.Tx, question Question) error {
	var options any

	if len(question.Options) > 0 {
		encoded, err := json.Marshal(question.Options)
		if err != nil {
			return fmt.Errorf("encode question options: %w", err)
		}

		options = encoded
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO clarifications (
			id, run_id, capture_id, position, prompt, kind, options, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, question.ID, question.RunID, question.CaptureID, question.Position,
		question.Prompt, question.Kind, options, question.Status)
	if err != nil {
		return fmt.Errorf("insert clarification: %w", err)
	}

	return nil
}

func insertAnswer(ctx context.Context, tx pgx.Tx, answer Answer) error {
	optionIDs := answer.OptionIDs
	if optionIDs == nil {
		optionIDs = []string{}
	}

	_, err := tx.Exec(ctx, `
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

func latestRunID(ctx context.Context, tx pgx.Tx, captureID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT id FROM agent_runs
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY round DESC, created_at DESC
		LIMIT 1
	`, captureID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("latest agent run: %w", err)
	}

	return &id, nil
}

func nextPosition(ctx context.Context, tx pgx.Tx, captureID uuid.UUID, runID *uuid.UUID) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(position), -1) + 1
		FROM clarifications
		WHERE capture_id = $1 AND run_id IS NOT DISTINCT FROM $2 AND deleted_at IS NULL
	`, captureID, runID).Scan(&n); err != nil {
		return 0, fmt.Errorf("next question position: %w", err)
	}

	return n, nil
}

func toOptions(in []agentcontract.QuestionOption) []Option {
	if len(in) == 0 {
		return nil
	}

	out := make([]Option, 0, len(in))
	for _, option := range in {
		out = append(out, Option{ID: option.ID, Label: option.Label, URL: option.URL})
	}

	return out
}
