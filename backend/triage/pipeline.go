// Package triage turns a queued capture into a validated plan (spec §8).
package triage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/integrations"
)

const (
	promptNameTriage = "triage"
	promptNameRepair = "repair"
	triggerCapture   = "capture"
	triggerRetry     = "retry"
	outcomeApproval  = "awaiting_approval"
	outcomeNoAction  = "no_action"
	outcomeInvalid   = "invalid"
	statusProposed   = "proposed"
	approvalManual   = "manual"
)

// ChatFunc returns the live chat client for the next model call.
type ChatFunc func() inference.Chat

// Pipeline runs one triage job.
type Pipeline struct {
	pool     *pgxpool.Pool
	captures *captures.Service
	store    *Store
	registry *integrations.Registry
	limits   config.Triage
	chat     ChatFunc
	model    func() string
	timeout  time.Duration
}

// Options configures a Pipeline.
type Options struct {
	Pool           *pgxpool.Pool
	Captures       *captures.Service
	Registry       *integrations.Registry
	Limits         config.Triage
	Chat           ChatFunc
	Model          func() string
	ContextTimeout time.Duration
}

// New returns a triage pipeline.
func New(opt Options) *Pipeline {
	return &Pipeline{
		pool:     opt.Pool,
		captures: opt.Captures,
		store:    NewStore(opt.Pool),
		registry: opt.Registry,
		limits:   opt.Limits,
		chat:     opt.Chat,
		model:    opt.Model,
		timeout:  opt.ContextTimeout,
	}
}

// Store returns the run and action store.
func (p *Pipeline) Store() *Store { return p.store }

type modelCall struct {
	raw       string
	reasoning string
	latency   time.Duration
}

// Run triages one capture that is already in triaging.
func (p *Pipeline) Run(ctx context.Context, captureID uuid.UUID) error {
	cap, err := p.captures.Get(ctx, captureID)
	if err != nil {
		return err
	}
	if cap.Status != captures.StatusTriaging {
		return nil
	}

	chat := p.chatClient()
	if chat == nil {
		return fmt.Errorf("%w: chat client is not configured", inference.ErrUnavailable)
	}

	schema, err := PlanSchema(p.registry, p.limits)
	if err != nil {
		return err
	}
	system, promptVersion, err := renderTriagePrompt(p.registry, schema)
	if err != nil {
		return err
	}
	snap := AssembleContext(ctx, cap, p.registry, p.timeout)
	contextJSON, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("encode context: %w", err)
	}

	messages := []inference.Message{
		{Role: "system", Text: system},
		{Role: "user", Text: userContextMessage(snap)},
	}

	started := time.Now()
	first, err := p.call(ctx, chat, messages, schema)
	if err != nil {
		return err
	}
	plan, actions, valErrs := p.validateRaw(ctx, cap, first.raw, schema)
	rawOutput := encodeRaw(first.raw, first.reasoning)
	promptUsed := promptNameTriage
	versionUsed := promptVersion

	if len(valErrs) > 0 {
		repairText, _, err := renderRepairPrompt(valErrs, first.raw)
		if err != nil {
			return err
		}
		repairMessages := append(append([]inference.Message{}, messages...),
			inference.Message{Role: "assistant", Text: first.raw},
			inference.Message{Role: "user", Text: repairText},
		)
		second, err := p.call(ctx, chat, repairMessages, schema)
		if err != nil {
			return err
		}
		plan, actions, valErrs = p.validateRaw(ctx, cap, second.raw, schema)
		rawOutput = encodeRaw(second.raw, second.reasoning)
		promptUsed = promptNameRepair
		_, repairVersion, err := renderRepairPrompt(valErrs, second.raw)
		if err != nil {
			return err
		}
		versionUsed = repairVersion
		if len(valErrs) > 0 {
			return p.finishInvalid(ctx, cap, contextJSON, rawOutput, promptUsed, versionUsed, valErrs, time.Since(started))
		}
	}

	return p.finishValid(ctx, cap, plan, actions, contextJSON, rawOutput, promptUsed, versionUsed, time.Since(started))
}

func (p *Pipeline) chatClient() inference.Chat {
	if p.chat == nil {
		return nil
	}
	return p.chat()
}

func (p *Pipeline) modelName() string {
	if p.model == nil {
		return ""
	}
	return p.model()
}

func (p *Pipeline) call(ctx context.Context, chat inference.Chat, messages []inference.Message, schema map[string]any) (modelCall, error) {
	start := time.Now()
	raw, reasoning, _, err := chat.Plan(ctx, messages, schema)
	if err != nil {
		return modelCall{}, err
	}
	return modelCall{raw: raw, reasoning: reasoning, latency: time.Since(start)}, nil
}

func (p *Pipeline) validateRaw(ctx context.Context, cap captures.Capture, raw string, schema map[string]any) (Plan, []ValidatedAction, []string) {
	plan, err := DecodePlan(raw)
	if err != nil {
		return Plan{}, nil, []string{err.Error()}
	}
	vc := integrations.ValidationContext{CaptureID: cap.ID.String(), Timezone: cap.CapturedTZ}
	actions, errs := ValidatePlan(ctx, plan, schema, p.registry, p.limits, vc)
	return plan, actions, errs
}

func (p *Pipeline) finishInvalid(ctx context.Context, cap captures.Capture, contextJSON []byte, rawOutput, promptName, promptVersion string, valErrs []string, latency time.Duration) error {
	errJSON, err := json.Marshal(valErrs)
	if err != nil {
		return fmt.Errorf("encode validation errors: %w", err)
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin invalid triage: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	round, err := p.store.nextRound(ctx, tx, cap.ID)
	if err != nil {
		return err
	}
	run := Run{
		ID:               uuid.New(),
		CaptureID:        cap.ID,
		Round:            round,
		Trigger:          triggerFor(round, cap),
		Model:            p.modelName(),
		PromptName:       promptName,
		PromptVersion:    promptVersion,
		Context:          contextJSON,
		Passes:           json.RawMessage(`[]`),
		RawOutput:        rawOutput,
		ValidationErrors: errJSON,
		Outcome:          outcomeInvalid,
		LatencyMS:        int(latency.Milliseconds()),
	}
	if err := p.store.insertRun(ctx, tx, run); err != nil {
		return err
	}
	reason := joinErrors(valErrs)
	if err := p.captures.TransitionTx(ctx, tx, cap.ID, captures.StatusFailed, &reason); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit invalid triage: %w", err)
	}
	return nil
}

func (p *Pipeline) finishValid(ctx context.Context, cap captures.Capture, plan Plan, actions []ValidatedAction, contextJSON []byte, rawOutput, promptName, promptVersion string, latency time.Duration) error {
	planJSON, err := json.Marshal(plan)
	if err != nil {
		return fmt.Errorf("encode plan: %w", err)
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin triage: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	round, err := p.store.nextRound(ctx, tx, cap.ID)
	if err != nil {
		return err
	}
	outcome := outcomeApproval
	next := captures.StatusAwaitingApproval
	var reason *string
	if len(actions) == 0 {
		outcome = outcomeNoAction
		next = captures.StatusNoAction
		msg := plan.Summary
		if msg == "" {
			msg = "nothing to do"
		}
		reason = &msg
	}
	run := Run{
		ID:            uuid.New(),
		CaptureID:     cap.ID,
		Round:         round,
		Trigger:       triggerFor(round, cap),
		Model:         p.modelName(),
		PromptName:    promptName,
		PromptVersion: promptVersion,
		Context:       contextJSON,
		Passes:        json.RawMessage(`[]`),
		RawOutput:     rawOutput,
		Plan:          planJSON,
		Outcome:       outcome,
		LatencyMS:     int(latency.Milliseconds()),
	}
	if err := p.store.insertRun(ctx, tx, run); err != nil {
		return err
	}
	for _, item := range actions {
		display := integrations.Display{Title: item.Plan.Type}
		if item.Type.Display != nil {
			display = item.Type.Display(item.Plan.Params, nil)
		}
		if err := p.store.insertAction(ctx, tx, Action{
			ID:           item.ID,
			TriageRunID:  run.ID,
			CaptureID:    cap.ID,
			Type:         item.Plan.Type,
			Params:       item.Plan.Params,
			DependsOn:    item.DependsOn,
			Display:      display,
			Rationale:    item.Plan.Rationale,
			Confidence:   item.Plan.Confidence,
			ApprovalMode: approvalManual,
			Status:       statusProposed,
		}); err != nil {
			return err
		}
	}
	if err := p.captures.TransitionTx(ctx, tx, cap.ID, next, reason); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit triage: %w", err)
	}
	return nil
}

func triggerFor(round int, cap captures.Capture) string {
	if cap.StatusReason != nil && round > 1 {
		return triggerRetry
	}
	if round > 1 {
		return triggerRetry
	}
	return triggerCapture
}

func encodeRaw(raw, reasoning string) string {
	payload := map[string]string{"content": raw}
	if reasoning != "" {
		payload["reasoning"] = reasoning
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return raw
	}
	return string(b)
}

func joinErrors(errs []string) string {
	if len(errs) == 0 {
		return "invalid plan"
	}
	out := errs[0]
	for _, err := range errs[1:] {
		out += "; " + err
	}
	return out
}
