// Package summaries writes short AI labels for the Chats sidebar.
package summaries

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

const (
	stageInitial = "initial"
	stageRefined = "refined"
	maxSummary   = 160
)

// ChatFunc returns the current chat client.
type ChatFunc func() inference.Chat

// Service generates and stores thread summaries.
type Service struct {
	pool      *pgxpool.Pool
	store     *store.Store
	threads   *threads.Service
	plans     *plans.Service
	questions *questions.Service
	jobs      *jobs.Client
	chat      ChatFunc
	idle      time.Duration
	enabled   bool
}

// New returns a summaries service.
func New(pool *pgxpool.Pool, threadSvc *threads.Service, planSvc *plans.Service, questionSvc *questions.Service, chat ChatFunc, idle time.Duration) *Service {
	if idle <= 0 {
		idle = time.Hour
	}

	return &Service{
		pool:      pool,
		store:     store.New(pool),
		threads:   threadSvc,
		plans:     planSvc,
		questions: questionSvc,
		chat:      chat,
		idle:      idle,
		enabled:   true,
	}
}

// SetEnabled turns summary generation on or off.
func (s *Service) SetEnabled(enabled bool) {
	s.enabled = enabled
}

// SetJobs attaches the River client used to enqueue summary jobs.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// Summarize writes an initial or refined summary for a thread.
func (s *Service) Summarize(ctx context.Context, threadID uuid.UUID, stage string) error {
	if !s.enabled {
		return nil
	}

	cap, err := s.threads.Get(ctx, threadID)
	if err != nil {
		return err
	}

	switch stage {
	case stageInitial:
		if cap.SummaryStage != nil {
			return nil
		}

		if !messageReady(cap) {
			return nil
		}

		return s.write(ctx, cap, stageInitial)
	case stageRefined:
		if s.RefineDelay(cap) > 0 {
			return nil
		}

		return s.write(ctx, cap, stageRefined)
	default:
		return fmt.Errorf("unknown summary stage %q", stage)
	}
}

// Backfill enqueues initial summaries for threads that have none.
func (s *Service) Backfill(ctx context.Context) error {
	if !s.enabled {
		return nil
	}

	if s.jobs == nil {
		return fmt.Errorf("jobs client is not configured")
	}

	rows, err := s.store.ListThreadsMissingSummary(ctx)
	if err != nil {
		return err
	}

	for _, row := range rows {
		cap := threads.Thread{
			ID:     row.ID,
			Body:   row.Body,
			Status: threads.Status(row.Status),
		}
		if !messageReady(cap) {
			continue
		}

		if err := s.store.InTx(ctx, func(st *store.Store) error {
			return s.jobs.Insert(ctx, st, jobs.SummarizeThreadArgs{
				ThreadID: row.ID,
				Stage:    stageInitial,
			}, jobs.SummarizeInsertOpts())
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) write(ctx context.Context, cap threads.Thread, stage string) error {
	chat := s.chatClient()
	if chat == nil {
		return fmt.Errorf("%w: chat client is not configured", inference.ErrUnavailable)
	}

	prompt, err := s.prompt(ctx, cap)
	if err != nil {
		return err
	}

	raw, _, _, err := chat.Plan(ctx, []inference.Message{
		{Role: "system", Text: "Write a short sidebar label for this chat. Use a few words, no trailing punctuation."},
		{Role: "user", Text: prompt},
	}, summarySchema())
	if err != nil {
		return err
	}

	var out struct {
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return fmt.Errorf("decode summary: %w", err)
	}

	text := clip(strings.TrimSpace(out.Summary))
	if text == "" {
		return fmt.Errorf("empty summary")
	}

	return s.store.InTx(ctx, func(st *store.Store) error {
		if err := st.UpdateThreadSummary(ctx, cap.ID, text, stage); err != nil {
			return err
		}

		if stage == stageRefined {
			return st.SetThreadSummaryJobID(ctx, cap.ID, nil)
		}

		return nil
	})
}

// RefineDelay is how long to wait before a refined summary can be written.
func (s *Service) RefineDelay(cap threads.Thread) time.Duration {
	switch cap.Status {
	case threads.StatusClarifying, threads.StatusAwaitingApproval,
		threads.StatusReceived, threads.StatusAwaitingTranscript, threads.StatusAwaitingAttachments,
		threads.StatusQueued, threads.StatusThinking, threads.StatusExecuting:
		return s.idle
	}

	wait := s.idle - time.Since(cap.UpdatedAt)
	if wait > 0 {
		return wait
	}

	return 0
}

func (s *Service) prompt(ctx context.Context, cap threads.Thread) (string, error) {
	var b strings.Builder

	body := strings.TrimSpace(cap.Body)
	if body == "" {
		body = "(no text)"
	}

	fmt.Fprintf(&b, "Opening message:\n%s\n", body)

	atts, err := s.store.ListAttachmentsByThreadIDs(ctx, []uuid.UUID{cap.ID})
	if err != nil {
		return "", err
	}

	if len(atts) > 0 {
		kinds := make([]string, 0, len(atts))
		for _, att := range atts {
			kinds = append(kinds, att.Kind)
		}

		fmt.Fprintf(&b, "Attachments: %s\n", strings.Join(kinds, ", "))
	}

	rounds, err := s.plans.RoundsByThread(ctx, cap.ID)
	if err != nil {
		return "", err
	}

	for _, round := range rounds {
		if strings.TrimSpace(round.Run.Summary) != "" {
			fmt.Fprintf(&b, "Agent: %s\n", strings.TrimSpace(round.Run.Summary))
		}

		for _, question := range round.Questions {
			fmt.Fprintf(&b, "Question: %s\n", question.Prompt)

			if question.Answer != nil && question.Answer.Text != nil {
				fmt.Fprintf(&b, "Answer: %s\n", *question.Answer.Text)
			}
		}

		for _, call := range round.Calls {
			label := call.Summary
			if label == "" {
				label = call.Server + "." + call.Tool
			}

			fmt.Fprintf(&b, "Tool: %s\n", label)
		}
	}

	notes, err := s.questions.ThreadNotes(ctx, cap.ID)
	if err != nil {
		return "", err
	}

	for _, note := range notes {
		if note.Answer != nil && note.Answer.Text != nil && strings.TrimSpace(*note.Answer.Text) != "" {
			fmt.Fprintf(&b, "Reply: %s\n", strings.TrimSpace(*note.Answer.Text))
		}
	}

	return b.String(), nil
}

func (s *Service) chatClient() inference.Chat {
	if s.chat == nil {
		return nil
	}

	return s.chat()
}

func messageReady(cap threads.Thread) bool {
	if cap.Status == threads.StatusAwaitingTranscript {
		return false
	}

	if cap.Status == threads.StatusAwaitingAttachments && strings.TrimSpace(cap.Body) == "" {
		return false
	}

	return true
}

func clip(text string) string {
	if utf8.RuneCountInString(text) <= maxSummary {
		return text
	}

	runes := []rune(text)

	return string(runes[:maxSummary])
}

func summarySchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary": map[string]any{"type": "string"},
		},
		"required":             []string{"summary"},
		"additionalProperties": false,
	}
}
