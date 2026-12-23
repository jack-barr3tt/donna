// Package plans owns agent runs, plans and tool calls (spec §5.1).
package plans

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/agentcontract"
	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/clarifications"
	"github.com/jack-barr3tt/donna/backend/jobs"
	"github.com/jack-barr3tt/donna/backend/media"
	"github.com/jack-barr3tt/donna/backend/memory"
	"github.com/jack-barr3tt/donna/backend/tools"
)

const (
	outcomeDone         = "done"
	outcomeInvalid      = "invalid"
	outcomePlan         = "plan"
	outcomeQuestions    = "questions"
	triggerCapture      = "capture"
	triggerRetry        = "retry"
	triggerRequeue      = "requeue"
	triggerPlanFinished = "plan_finished"

	callProposed  = "proposed"
	callApproved  = "approved"
	callRejected  = "rejected"
	callCancelled = "cancelled"
	callExecuting = "executing"
	callDone      = "done"
	callFailed    = "failed"
	callUnknown   = "unknown"

	planAwaiting  = "awaiting_approval"
	planExecuting = "executing"
	planFinished  = "finished"
	planCancelled = "cancelled"

	decidedByUser = "user"
)

// Run is one stored agent round.
type Run struct {
	ID               uuid.UUID
	CaptureID        uuid.UUID
	Round            int
	Trigger          string
	UndoCallID       *uuid.UUID
	Model            string
	PromptName       string
	PromptVersion    string
	Steps            json.RawMessage
	Tainted          bool
	RawOutput        string
	Outcome          string
	Summary          string
	ValidationErrors json.RawMessage
	LatencyMS        int
	CreatedAt        time.Time
}

// Plan is the impure calls proposed by one run.
type Plan struct {
	ID        uuid.UUID
	RunID     uuid.UUID
	CaptureID uuid.UUID
	Summary   string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
	Calls     []Call
}

// Call is one impure tool call in a plan.
type Call struct {
	ID           uuid.UUID
	PlanID       uuid.UUID
	CaptureID    uuid.UUID
	Position     int
	Server       string
	Tool         string
	Arguments    json.RawMessage
	Summary      string
	Status       string
	DecidedBy    *string
	RejectReason *string
	Result       *string
	Error        *string
	DecidedAt    *time.Time
	ExecutedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Round is a run with its optional plan and questions, as shown on capture detail.
type Round struct {
	Run       Run
	Plan      *Plan
	Questions []clarifications.Question
}

// Service reads and writes runs, plans and tool calls, and implements the
// Core operations the agent needs.
type Service struct {
	pool           *pgxpool.Pool
	captures       *captures.Service
	clarifications *clarifications.Service
	jobs           *jobs.Client
	executor       tools.Executor
	memory         *memory.Service
	attachments    *attachments.Service
	images         *media.Cache
	vision         func() bool
	maxRounds      int
}

var _ agentcontract.Core = (*Service)(nil)

// New returns a plans service. maxRounds is agent.max_rounds; a capture pauses
// when that many rounds have finished since the last capture, requeue or undo.
func New(pool *pgxpool.Pool, svc *captures.Service, maxRounds int) *Service {
	return &Service{pool: pool, captures: svc, maxRounds: maxRounds}
}

// SetJobs attaches the River client used to enqueue execution and the next round.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// SetExecutor attaches the impure-tool runner used after approval.
func (s *Service) SetExecutor(executor tools.Executor) {
	s.executor = executor
}

// SetMemory attaches Donna Memory so LoadThread can add pinned memories.
func (s *Service) SetMemory(store *memory.Service) {
	s.memory = store
}

// SetClarifications attaches the questions store used for rounds and dismiss.
func (s *Service) SetClarifications(store *clarifications.Service) {
	s.clarifications = store
}

// SetImages attaches capture images so LoadThread can add metadata and, when
// vision is on, resized JPEGs.
func (s *Service) SetImages(atts *attachments.Service, cache *media.Cache, vision func() bool) {
	s.attachments = atts
	s.images = cache
	s.vision = vision
}

// LoadThread marks a queued capture as triaging and returns its thread.
// When the round limit is already reached, it pauses the capture instead.
func (s *Service) LoadThread(ctx context.Context, captureID uuid.UUID, trigger string) (agentcontract.Thread, error) {
	cap, err := s.captures.Get(ctx, captureID)
	if err != nil {
		return agentcontract.Thread{}, err
	}

	if trigger == "" {
		trigger = triggerCapture
	}

	if cap.Status == captures.StatusQueued {
		rounds, err := s.RoundsByCapture(ctx, captureID)
		if err != nil {
			return agentcontract.Thread{}, err
		}

		if s.maxRounds > 0 && !resetsRoundCount(trigger) && roundsSinceReset(rounds) >= s.maxRounds {
			reason := fmt.Sprintf("Paused after %d rounds. Continue to keep going.", s.maxRounds)
			if err := s.captures.Transition(ctx, captureID, captures.StatusPaused, &reason); err != nil {
				return agentcontract.Thread{}, err
			}

			cap, err = s.captures.Get(ctx, captureID)
			if err != nil {
				return agentcontract.Thread{}, err
			}

			return agentcontract.Thread{
				CaptureID: cap.ID,
				Status:    string(cap.Status),
				Skip:      true,
			}, nil
		}

		if err := s.captures.Transition(ctx, captureID, captures.StatusTriaging, nil); err != nil {
			return agentcontract.Thread{}, err
		}

		cap, err = s.captures.Get(ctx, captureID)
		if err != nil {
			return agentcontract.Thread{}, err
		}
	}

	return s.assembleThread(ctx, cap, trigger, cap.Status != captures.StatusTriaging)
}

func (s *Service) assembleThread(ctx context.Context, cap captures.Capture, trigger string, skip bool) (agentcontract.Thread, error) {
	thread := agentcontract.Thread{
		CaptureID:  cap.ID,
		Source:     cap.Source,
		Body:       cap.Body,
		CapturedAt: cap.CapturedAt,
		CapturedTZ: cap.CapturedTZ,
		Metadata:   cap.Metadata,
		Trust:      cap.Trust,
		Status:     string(cap.Status),
		Trigger:    trigger,
		Skip:       skip,
	}
	if skip {
		return thread, nil
	}

	rounds, err := s.RoundsByCapture(ctx, cap.ID)
	if err != nil {
		return agentcontract.Thread{}, err
	}

	thread.Rounds = make([]agentcontract.Round, 0, len(rounds))
	tainted := cap.Trust == "untrusted"

	for _, round := range rounds {
		item := threadRound(round)
		thread.Rounds = append(thread.Rounds, item)

		if round.Run.Tainted {
			tainted = true
		}
	}

	if s.clarifications != nil {
		notes, err := s.clarifications.CaptureNotes(ctx, cap.ID)
		if err != nil {
			return agentcontract.Thread{}, err
		}

		thread.Notes = threadQuestions(notes)
	}

	if s.memory != nil {
		pinned, err := s.memory.Pinned(ctx)
		if err != nil {
			return agentcontract.Thread{}, err
		}

		thread.Pinned = make([]agentcontract.PinnedMemory, 0, len(pinned))
		for _, item := range pinned {
			thread.Pinned = append(thread.Pinned, agentcontract.PinnedMemory{
				ID:        item.ID,
				Subject:   item.Subject,
				Content:   item.Content,
				Tags:      item.Tags,
				Confirmed: item.Confirmed,
			})
		}
	}

	images, err := s.threadImages(ctx, cap)
	if err != nil {
		return agentcontract.Thread{}, err
	}

	thread.Images = images

	if cap.ParentCaptureID != nil {
		parent, err := s.captures.Get(ctx, *cap.ParentCaptureID)
		if err != nil {
			return agentcontract.Thread{}, err
		}

		parentThread, err := s.assembleThread(ctx, parent, "", false)
		if err != nil {
			return agentcontract.Thread{}, err
		}

		thread.Parent = &parentThread
		if parentThread.Tainted {
			tainted = true
		}
	}

	thread.Tainted = tainted

	return thread, nil
}

func (s *Service) threadImages(ctx context.Context, cap captures.Capture) ([]agentcontract.Image, error) {
	if s.attachments == nil {
		return nil, nil
	}

	atts, err := s.attachments.ListImages(ctx, cap.ID)
	if err != nil {
		return nil, err
	}

	if len(atts) == 0 {
		return nil, nil
	}

	meta := imageMetadata(cap.Metadata)
	vision := s.vision != nil && s.vision()
	out := make([]agentcontract.Image, 0, len(atts))

	for i, att := range atts {
		item := agentcontract.Image{ID: att.ID}
		if i < len(meta) {
			item.TakenAt = meta[i].TakenAt
			item.PlaceName = meta[i].PlaceName
			item.Locality = meta[i].Locality
		}

		if vision && s.images != nil && att.UploadedAt != nil && att.PurgedAt == nil {
			jpegBytes, err := s.prepareImage(ctx, att.ID)
			if err == nil {
				item.JPEG = jpegBytes
			}
		}

		out = append(out, item)
	}

	return out, nil
}

func (s *Service) prepareImage(ctx context.Context, id uuid.UUID) ([]byte, error) {
	_, body, err := s.attachments.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()

	return s.images.Prepare(body)
}

type imageMeta struct {
	TakenAt   string
	PlaceName string
	Locality  string
}

func imageMetadata(meta map[string]any) []imageMeta {
	if meta == nil {
		return nil
	}

	raw, ok := meta["images"]
	if !ok {
		return nil
	}

	items, ok := raw.([]any)
	if !ok {
		return nil
	}

	out := make([]imageMeta, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, imageMeta{})
			continue
		}

		out = append(out, imageMeta{
			TakenAt:   stringField(m, "taken_at"),
			PlaceName: stringField(m, "place_name"),
			Locality:  stringField(m, "locality"),
		})
	}

	return out
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}

	s, _ := v.(string)

	return s
}

// EffectiveTaint reports whether the capture is tainted (spec §11).
func (s *Service) EffectiveTaint(ctx context.Context, captureID uuid.UUID) (bool, error) {
	cap, err := s.captures.Get(ctx, captureID)
	if err != nil {
		return false, err
	}

	thread, err := s.assembleThread(ctx, cap, "", false)
	if err != nil {
		return false, err
	}

	return thread.Tainted, nil
}

// StoreRound writes the round and applies the capture status for its outcome.
func (s *Service) StoreRound(ctx context.Context, captureID uuid.UUID, out agentcontract.RoundOutcome) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin store round: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cap, err := s.captures.Get(ctx, captureID)
	if err != nil {
		return err
	}

	round, err := nextRound(ctx, tx, captureID)
	if err != nil {
		return err
	}

	if out.Trigger == "" {
		out.Trigger = triggerFor(round, cap)
	}

	if len(out.Steps) == 0 {
		out.Steps = json.RawMessage(`[]`)
	}

	runID := uuid.New()

	var errJSON []byte
	if len(out.ValidationErrors) > 0 {
		errJSON, err = json.Marshal(out.ValidationErrors)
		if err != nil {
			return fmt.Errorf("encode validation errors: %w", err)
		}
	}

	if err := insertRun(ctx, tx, Run{
		ID:               runID,
		CaptureID:        captureID,
		Round:            round,
		Trigger:          out.Trigger,
		UndoCallID:       out.UndoCallID,
		Model:            out.Model,
		PromptName:       out.PromptName,
		PromptVersion:    out.PromptVersion,
		Steps:            out.Steps,
		Tainted:          out.Tainted,
		RawOutput:        out.RawOutput,
		Outcome:          out.Outcome,
		Summary:          out.Summary,
		ValidationErrors: errJSON,
		LatencyMS:        out.LatencyMS,
	}); err != nil {
		return err
	}

	var (
		next   captures.Status
		reason *string
	)

	switch out.Outcome {
	case outcomeInvalid:
		next = captures.StatusFailed
		msg := joinErrors(out.ValidationErrors)
		reason = &msg
	case outcomePlan:
		if out.Plan == nil {
			return fmt.Errorf("plan outcome requires a plan")
		}

		if err := insertPlan(ctx, tx, runID, captureID, *out.Plan); err != nil {
			return err
		}

		next = captures.StatusAwaitingApproval
	case outcomeQuestions:
		if s.clarifications == nil {
			return fmt.Errorf("clarifications store is not configured")
		}

		if len(out.Questions) == 0 {
			return fmt.Errorf("questions outcome requires questions")
		}

		if err := s.clarifications.StoreQuestionsTx(ctx, tx, runID, captureID, out.Questions); err != nil {
			return err
		}

		next = captures.StatusClarifying
	case outcomeDone:
		changed, err := s.captureChanged(ctx, tx, captureID)
		if err != nil {
			return err
		}

		next = captures.StatusNoAction
		if changed {
			next = captures.StatusActioned
		}

		if out.Summary != "" {
			msg := out.Summary
			reason = &msg
		}
	default:
		return fmt.Errorf("unknown round outcome %q", out.Outcome)
	}

	if err := s.captures.TransitionTx(ctx, tx, captureID, next, reason); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit store round: %w", err)
	}

	return nil
}

// RoundsByCapture returns rounds for a capture, oldest first.
func (s *Service) RoundsByCapture(ctx context.Context, captureID uuid.UUID) ([]Round, error) {
	runs, err := s.runsByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	plansByRun, err := s.plansByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	questionsByRun := map[uuid.UUID][]clarifications.Question{}

	if s.clarifications != nil {
		all, err := s.clarifications.ByCapture(ctx, captureID)
		if err != nil {
			return nil, err
		}

		for _, question := range all {
			if question.RunID == nil {
				continue
			}

			questionsByRun[*question.RunID] = append(questionsByRun[*question.RunID], question)
		}
	}

	out := make([]Round, 0, len(runs))
	for _, run := range runs {
		round := Round{Run: run, Questions: questionsByRun[run.ID]}
		if plan, ok := plansByRun[run.ID]; ok {
			p := plan
			round.Plan = &p
		}

		if round.Questions == nil {
			round.Questions = []clarifications.Question{}
		}

		out = append(out, round)
	}

	return out, nil
}

func (s *Service) runsByCapture(ctx context.Context, captureID uuid.UUID) ([]Run, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, capture_id, round, trigger, undo_call_id, COALESCE(model, ''),
		       COALESCE(prompt_name, ''), COALESCE(prompt_version, ''), steps, tainted,
		       COALESCE(raw_output, ''), COALESCE(outcome, ''), COALESCE(summary, ''),
		       validation_errors, COALESCE(latency_ms, 0), created_at
		FROM agent_runs
		WHERE capture_id = $1 AND deleted_at IS NULL
		ORDER BY round ASC, created_at ASC
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list agent runs: %w", err)
	}
	defer rows.Close()

	var out []Run

	for rows.Next() {
		var run Run
		if err := rows.Scan(
			&run.ID, &run.CaptureID, &run.Round, &run.Trigger, &run.UndoCallID, &run.Model,
			&run.PromptName, &run.PromptVersion, &run.Steps, &run.Tainted, &run.RawOutput,
			&run.Outcome, &run.Summary, &run.ValidationErrors, &run.LatencyMS, &run.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent run: %w", err)
		}

		out = append(out, run)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list agent runs: %w", err)
	}

	if out == nil {
		out = []Run{}
	}

	return out, nil
}

func (s *Service) plansByCapture(ctx context.Context, captureID uuid.UUID) (map[uuid.UUID]Plan, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, run_id, capture_id, summary, status, created_at, updated_at
		FROM plans
		WHERE capture_id = $1 AND deleted_at IS NULL
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID]Plan)

	var ids []uuid.UUID

	for rows.Next() {
		var plan Plan
		if err := rows.Scan(&plan.ID, &plan.RunID, &plan.CaptureID, &plan.Summary, &plan.Status, &plan.CreatedAt, &plan.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}

		plan.Calls = []Call{}
		out[plan.RunID] = plan
		ids = append(ids, plan.ID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}

	if len(ids) == 0 {
		return out, nil
	}

	calls, err := s.callsByPlanIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for runID, plan := range out {
		plan.Calls = calls[plan.ID]
		if plan.Calls == nil {
			plan.Calls = []Call{}
		}

		out[runID] = plan
	}

	return out, nil
}

func (s *Service) callsByPlanIDs(ctx context.Context, planIDs []uuid.UUID) (map[uuid.UUID][]Call, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, plan_id, capture_id, position, server, tool, arguments, summary, status,
		       decided_by, reject_reason, result, error, decided_at, executed_at, created_at, updated_at
		FROM tool_calls
		WHERE plan_id = ANY($1) AND deleted_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, planIDs)
	if err != nil {
		return nil, fmt.Errorf("list tool calls: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID][]Call)

	for rows.Next() {
		var call Call
		if err := rows.Scan(
			&call.ID, &call.PlanID, &call.CaptureID, &call.Position, &call.Server, &call.Tool,
			&call.Arguments, &call.Summary, &call.Status, &call.DecidedBy, &call.RejectReason,
			&call.Result, &call.Error, &call.DecidedAt, &call.ExecutedAt, &call.CreatedAt, &call.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tool call: %w", err)
		}

		out[call.PlanID] = append(out[call.PlanID], call)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tool calls: %w", err)
	}

	return out, nil
}

func nextRound(ctx context.Context, tx pgx.Tx, captureID uuid.UUID) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(round), 0) FROM agent_runs WHERE capture_id = $1 AND deleted_at IS NULL
	`, captureID).Scan(&n); err != nil {
		return 0, fmt.Errorf("next agent round: %w", err)
	}

	return n + 1, nil
}

func insertRun(ctx context.Context, tx pgx.Tx, run Run) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO agent_runs (
			id, capture_id, round, trigger, undo_call_id, model, prompt_name, prompt_version,
			steps, tainted, raw_output, outcome, summary, validation_errors, latency_ms
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`, run.ID, run.CaptureID, run.Round, run.Trigger, run.UndoCallID, nullIfEmpty(run.Model),
		nullIfEmpty(run.PromptName), nullIfEmpty(run.PromptVersion), run.Steps, run.Tainted,
		nullIfEmpty(run.RawOutput), nullIfEmpty(run.Outcome), nullIfEmpty(run.Summary),
		nullableJSON(run.ValidationErrors), run.LatencyMS)
	if err != nil {
		return fmt.Errorf("insert agent run: %w", err)
	}

	return nil
}

func threadRound(round Round) agentcontract.Round {
	item := agentcontract.Round{
		ID:        round.Run.ID,
		Round:     round.Run.Round,
		Trigger:   round.Run.Trigger,
		Outcome:   round.Run.Outcome,
		Summary:   round.Run.Summary,
		Tainted:   round.Run.Tainted,
		Steps:     decodeSteps(round.Run.Steps),
		Questions: threadQuestions(round.Questions),
	}
	if round.Plan == nil {
		return item
	}

	plan := agentcontract.Plan{Summary: round.Plan.Summary, Status: round.Plan.Status}
	for _, call := range round.Plan.Calls {
		converted := agentcontract.Call{
			Server:    call.Server,
			Tool:      call.Tool,
			Arguments: call.Arguments,
			Summary:   call.Summary,
			Status:    call.Status,
		}
		if call.Result != nil {
			converted.Result = *call.Result
		}

		if call.Error != nil {
			converted.Error = *call.Error
		}

		if call.RejectReason != nil {
			converted.RejectReason = *call.RejectReason
		}

		plan.Calls = append(plan.Calls, converted)
	}

	item.Plan = &plan

	return item
}

func threadQuestions(questions []clarifications.Question) []agentcontract.Question {
	out := make([]agentcontract.Question, 0, len(questions))
	for _, question := range questions {
		item := agentcontract.Question{
			ID:     question.ID,
			Prompt: question.Prompt,
			Kind:   question.Kind,
			Status: question.Status,
		}
		for _, option := range question.Options {
			item.Options = append(item.Options, agentcontract.QuestionOption{
				ID:    option.ID,
				Label: option.Label,
				URL:   option.URL,
			})
		}

		if question.Answer != nil {
			answer := agentcontract.QuestionAnswer{
				OptionIDs: question.Answer.OptionIDs,
				Skipped:   question.Answer.Skipped,
			}
			if question.Answer.Value != nil {
				answer.Value = *question.Answer.Value
			}

			if question.Answer.Text != nil {
				answer.Text = *question.Answer.Text
			}

			item.Answer = &answer
		}

		out = append(out, item)
	}

	return out
}

func insertPlan(ctx context.Context, tx pgx.Tx, runID, captureID uuid.UUID, proposed agentcontract.ProposedPlan) error {
	planID := uuid.New()

	_, err := tx.Exec(ctx, `
		INSERT INTO plans (id, run_id, capture_id, summary, status)
		VALUES ($1, $2, $3, $4, 'awaiting_approval')
	`, planID, runID, captureID, proposed.Summary)
	if err != nil {
		return fmt.Errorf("insert plan: %w", err)
	}

	for i, call := range proposed.Calls {
		args := call.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO tool_calls (
				id, plan_id, capture_id, position, server, tool, arguments, summary, status
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'proposed')
		`, uuid.New(), planID, captureID, i, call.Server, call.Tool, args, call.Summary)
		if err != nil {
			return fmt.Errorf("insert tool call: %w", err)
		}
	}

	return nil
}

func triggerFor(round int, cap captures.Capture) string {
	if cap.StatusReason != nil && round > 1 {
		return triggerRetry
	}

	if round > 1 {
		return triggerRequeue
	}

	return triggerCapture
}

func resetsRoundCount(trigger string) bool {
	switch trigger {
	case triggerCapture, triggerRequeue, "undo", "followup":
		return true
	default:
		return false
	}
}

func roundsSinceReset(rounds []Round) int {
	start := 0

	for i, round := range rounds {
		switch round.Run.Trigger {
		case triggerCapture, triggerRequeue, "undo", "followup":
			start = i
		}
	}

	if len(rounds) == 0 {
		return 0
	}

	return len(rounds) - start
}

func (s *Service) captureChanged(ctx context.Context, tx pgx.Tx, captureID uuid.UUID) (bool, error) {
	var n int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM tool_calls
		WHERE capture_id = $1 AND status = 'done' AND deleted_at IS NULL
	`, captureID).Scan(&n); err != nil {
		return false, fmt.Errorf("count successful calls: %w", err)
	}

	return n > 0, nil
}

func decodeSteps(raw json.RawMessage) []agentcontract.PureTurn {
	if len(raw) == 0 {
		return nil
	}

	var turns []agentcontract.PureTurn
	if err := json.Unmarshal(raw, &turns); err == nil {
		return turns
	}

	var generic []map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil
	}

	out := make([]agentcontract.PureTurn, 0, len(generic))
	for _, item := range generic {
		b, err := json.Marshal(item)
		if err != nil {
			continue
		}

		var turn agentcontract.PureTurn
		if err := json.Unmarshal(b, &turn); err != nil {
			continue
		}

		out = append(out, turn)
	}

	return out
}

func joinErrors(errs []string) string {
	if len(errs) == 0 {
		return "invalid output"
	}

	out := errs[0]
	for _, err := range errs[1:] {
		out += "; " + err
	}

	return out
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}

	return s
}

func nullableJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}

	return raw
}
