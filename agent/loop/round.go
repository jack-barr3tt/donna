package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/store"
)

// StoreRound writes the round and applies the capture status for its outcome.
func (r *Runner) StoreRound(ctx context.Context, captureID uuid.UUID, out RoundOutcome) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin store round: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cap, err := r.captures.Get(ctx, captureID)
	if err != nil {
		return err
	}

	st := r.db.Using(tx)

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

	if err := st.InsertAgentRun(ctx, store.AgentRun{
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
		if r.clarifications == nil {
			return fmt.Errorf("clarifications store is not configured")
		}

		if len(out.Questions) == 0 {
			return fmt.Errorf("questions outcome requires questions")
		}

		if err := r.clarifications.StoreQuestionsTx(ctx, tx, runID, captureID, proposedQuestions(out.Questions)); err != nil {
			return err
		}

		next = captures.StatusClarifying
	case outcomeDone:
		n, err := st.CountDoneCalls(ctx, captureID)
		if err != nil {
			return err
		}

		next = captures.StatusNoAction
		if n > 0 {
			next = captures.StatusActioned
		}

		if out.Summary != "" {
			msg := out.Summary
			reason = &msg
		}
	default:
		return fmt.Errorf("unknown round outcome %q", out.Outcome)
	}

	if err := r.captures.TransitionTx(ctx, tx, captureID, next, reason); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit store round: %w", err)
	}

	return nil
}

func insertPlan(ctx context.Context, st *store.Store, runID, captureID uuid.UUID, proposed ProposedPlan) error {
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

func proposedQuestions(in []ProposedQuestion) []clarifications.ProposedQuestion {
	out := make([]clarifications.ProposedQuestion, 0, len(in))
	for _, question := range in {
		item := clarifications.ProposedQuestion{
			ID:     question.ID,
			Prompt: question.Prompt,
			Kind:   question.Kind,
		}
		for _, option := range question.Options {
			item.Options = append(item.Options, clarifications.Option{
				ID:    option.ID,
				Label: option.Label,
				URL:   option.URL,
			})
		}

		out = append(out, item)
	}

	return out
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
