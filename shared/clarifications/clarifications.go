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

	"github.com/jack-barr3tt/donna/shared/agentcontract"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/store"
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
	db       *store.Store
	captures *captures.Service
}

// New returns a clarifications service.
func New(pool *pgxpool.Pool, svc *captures.Service) *Service {
	return &Service{pool: pool, db: store.New(pool), captures: svc}
}

// StoreQuestionsTx inserts the agent's questions, then a synthetic "Anything else?"
// question, on tx.
func (s *Service) StoreQuestionsTx(ctx context.Context, tx pgx.Tx, runID, captureID uuid.UUID, questions []agentcontract.ProposedQuestion) error {
	for i, question := range questions {
		if err := insertQuestion(ctx, s.db.Using(tx), Question{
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

	return insertQuestion(ctx, s.db.Using(tx), Question{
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

	st := s.db.Using(tx)

	runID, err := st.LatestAgentRunID(ctx, captureID)
	if err != nil {
		return err
	}

	position, err := st.NextClarificationPosition(ctx, captureID, runID)
	if err != nil {
		return err
	}

	questionID := uuid.New()
	if err := insertQuestion(ctx, st, Question{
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

	return insertAnswer(ctx, st, Answer{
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
	tx, err := s.db.Begin(ctx)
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
	return s.db.Using(tx).SupersedeOpenClarifications(ctx, captureID)
}

// ByCapture returns questions for a capture, oldest first, with the winning answer.
func (s *Service) ByCapture(ctx context.Context, captureID uuid.UUID) ([]Question, error) {
	return s.byCapture(ctx, s.db, captureID)
}

// ByRun returns questions stored on one run.
func (s *Service) ByRun(ctx context.Context, runID uuid.UUID) ([]Question, error) {
	rows, err := s.db.ListClarificationsByRun(ctx, runID)
	if err != nil {
		return nil, err
	}

	questions, err := fromStoreQuestions(rows)
	if err != nil {
		return nil, err
	}

	return s.attachAnswers(ctx, s.db, questions)
}

// CaptureNotes returns requeue notes that are not attached to a run.
func (s *Service) CaptureNotes(ctx context.Context, captureID uuid.UUID) ([]Question, error) {
	rows, err := s.db.ListCaptureNotes(ctx, captureID)
	if err != nil {
		return nil, err
	}

	questions, err := fromStoreQuestions(rows)
	if err != nil {
		return nil, err
	}

	return s.attachAnswers(ctx, s.db, questions)
}

func (s *Service) byCapture(ctx context.Context, st *store.Store, captureID uuid.UUID) ([]Question, error) {
	rows, err := st.ListClarificationsByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	questions, err := fromStoreQuestions(rows)
	if err != nil {
		return nil, err
	}

	return s.attachAnswers(ctx, st, questions)
}

func fromStoreQuestions(rows []store.Clarification) ([]Question, error) {
	out := make([]Question, 0, len(rows))
	for _, row := range rows {
		question, err := fromStoreQuestion(row)
		if err != nil {
			return nil, err
		}

		out = append(out, question)
	}

	if out == nil {
		out = []Question{}
	}

	return out, nil
}

func fromStoreQuestion(row store.Clarification) (Question, error) {
	question := Question{
		ID: row.ID, RunID: row.RunID, CaptureID: row.CaptureID, Position: row.Position,
		Prompt: row.Prompt, Kind: row.Kind, Status: row.Status,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if len(row.Options) > 0 && string(row.Options) != "null" {
		if err := json.Unmarshal(row.Options, &question.Options); err != nil {
			return Question{}, fmt.Errorf("decode question options: %w", err)
		}
	}

	return question, nil
}

func (s *Service) attachAnswers(ctx context.Context, st *store.Store, questions []Question) ([]Question, error) {
	if len(questions) == 0 {
		return questions, nil
	}

	ids := make([]uuid.UUID, 0, len(questions))
	for _, question := range questions {
		ids = append(ids, question.ID)
	}

	rows, err := st.ListWinningAnswers(ctx, ids)
	if err != nil {
		return nil, err
	}

	byQuestion := make(map[uuid.UUID]Answer)
	for _, row := range rows {
		byQuestion[row.ClarificationID] = Answer{
			ID: row.ID, ClarificationID: row.ClarificationID, OptionIDs: row.OptionIDs,
			Value: row.Value, Text: row.Text, Skipped: row.Skipped,
			AnsweredAt: row.AnsweredAt, ReceivedAt: row.ReceivedAt,
		}
	}

	for i, question := range questions {
		if answer, ok := byQuestion[question.ID]; ok {
			copied := answer
			questions[i].Answer = &copied
		}
	}

	return questions, nil
}

func insertQuestion(ctx context.Context, st *store.Store, question Question) error {
	var options json.RawMessage

	if len(question.Options) > 0 {
		encoded, err := json.Marshal(question.Options)
		if err != nil {
			return fmt.Errorf("encode question options: %w", err)
		}

		options = encoded
	}

	return st.InsertClarification(ctx, store.Clarification{
		ID: question.ID, RunID: question.RunID, CaptureID: question.CaptureID,
		Position: question.Position, Prompt: question.Prompt, Kind: question.Kind,
		Options: options, Status: question.Status,
	})
}

func insertAnswer(ctx context.Context, st *store.Store, answer Answer) error {
	return st.InsertClarificationAnswer(ctx, store.ClarificationAnswer{
		ID: answer.ID, ClarificationID: answer.ClarificationID, OptionIDs: answer.OptionIDs,
		Value: answer.Value, Text: answer.Text, Skipped: answer.Skipped,
		AnsweredAt: answer.AnsweredAt, ReceivedAt: answer.ReceivedAt,
	})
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
