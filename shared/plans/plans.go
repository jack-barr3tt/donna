// Package plans owns agent runs, plans and tool calls (spec §5.1).
package plans

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/agentcontract"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/tools"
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
	db             *store.Store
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
	return &Service{pool: pool, db: store.New(pool), captures: svc, maxRounds: maxRounds}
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
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin store round: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cap, err := s.captures.Get(ctx, captureID)
	if err != nil {
		return err
	}

	st := s.db.Using(tx)

	round, err := st.NextAgentRound(ctx, captureID)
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

	if err := insertRun(ctx, st, Run{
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

		if err := insertPlan(ctx, st, runID, captureID, *out.Plan); err != nil {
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
		changed, err := s.captureChanged(ctx, st, captureID)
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
	rows, err := s.db.ListAgentRuns(ctx, captureID)
	if err != nil {
		return nil, err
	}

	out := make([]Run, len(rows))
	for i, run := range rows {
		out[i] = fromStoreRun(run)
	}

	return out, nil
}

func (s *Service) plansByCapture(ctx context.Context, captureID uuid.UUID) (map[uuid.UUID]Plan, error) {
	rows, err := s.db.ListPlansByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID]Plan)

	var ids []uuid.UUID

	for _, row := range rows {
		plan := fromStorePlan(row)
		plan.Calls = []Call{}
		out[plan.RunID] = plan
		ids = append(ids, plan.ID)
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
	rows, err := s.db.ListToolCallsByPlanIDs(ctx, planIDs)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID][]Call)

	for _, row := range rows {
		call := fromStoreCall(row)
		out[call.PlanID] = append(out[call.PlanID], call)
	}

	return out, nil
}

func insertRun(ctx context.Context, st *store.Store, run Run) error {
	return st.InsertAgentRun(ctx, store.AgentRun{
		ID: run.ID, CaptureID: run.CaptureID, Round: run.Round, Trigger: run.Trigger,
		UndoCallID: run.UndoCallID, Model: run.Model, PromptName: run.PromptName,
		PromptVersion: run.PromptVersion, Steps: run.Steps, Tainted: run.Tainted,
		RawOutput: run.RawOutput, Outcome: run.Outcome, Summary: run.Summary,
		ValidationErrors: run.ValidationErrors, LatencyMS: run.LatencyMS,
	})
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

func insertPlan(ctx context.Context, st *store.Store, runID, captureID uuid.UUID, proposed agentcontract.ProposedPlan) error {
	planID := uuid.New()

	if err := st.InsertPlan(ctx, planID, runID, captureID, proposed.Summary); err != nil {
		return err
	}

	for i, call := range proposed.Calls {
		args := call.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}

		if err := st.InsertToolCall(ctx, store.ToolCall{
			ID: uuid.New(), PlanID: planID, CaptureID: captureID, Position: i,
			Server: call.Server, Tool: call.Tool, Arguments: args, Summary: call.Summary,
		}); err != nil {
			return err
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

func (s *Service) captureChanged(ctx context.Context, st *store.Store, captureID uuid.UUID) (bool, error) {
	n, err := st.CountDoneCalls(ctx, captureID)
	if err != nil {
		return false, err
	}

	return n > 0, nil
}

func fromStoreRun(run store.AgentRun) Run {
	return Run{
		ID: run.ID, CaptureID: run.CaptureID, Round: run.Round, Trigger: run.Trigger,
		UndoCallID: run.UndoCallID, Model: run.Model, PromptName: run.PromptName,
		PromptVersion: run.PromptVersion, Steps: run.Steps, Tainted: run.Tainted,
		RawOutput: run.RawOutput, Outcome: run.Outcome, Summary: run.Summary,
		ValidationErrors: run.ValidationErrors, LatencyMS: run.LatencyMS, CreatedAt: run.CreatedAt,
	}
}

func fromStorePlan(plan store.Plan) Plan {
	return Plan{
		ID: plan.ID, RunID: plan.RunID, CaptureID: plan.CaptureID, Summary: plan.Summary,
		Status: plan.Status, CreatedAt: plan.CreatedAt, UpdatedAt: plan.UpdatedAt,
	}
}

func fromStoreCall(call store.ToolCall) Call {
	return Call{
		ID: call.ID, PlanID: call.PlanID, CaptureID: call.CaptureID, Position: call.Position,
		Server: call.Server, Tool: call.Tool, Arguments: call.Arguments, Summary: call.Summary,
		Status: call.Status, DecidedBy: call.DecidedBy, RejectReason: call.RejectReason,
		Result: call.Result, Error: call.Error, DecidedAt: call.DecidedAt, ExecutedAt: call.ExecutedAt,
		CreatedAt: call.CreatedAt, UpdatedAt: call.UpdatedAt,
	}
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
