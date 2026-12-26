package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
)

// StoreRound writes the round and applies the capture status for its outcome.
func (r *Runner) StoreRound(ctx context.Context, captureID uuid.UUID, out RoundOutcome) error {
	return r.db.WithTx(ctx, func(st *store.Store) error {
		return r.storeRound(ctx, st, captureID, out)
	})
}

func (r *Runner) storeRound(ctx context.Context, st *store.Store, captureID uuid.UUID, out RoundOutcome) error {
	cap, err := r.captures.Using(st).Get(ctx, captureID)
	if err != nil {
		return err
	}

	round, err := st.NextAgentRound(ctx, captureID)
	if err != nil {
		return err
	}

	if out.Trigger == "" {
		out.Trigger = triggerFor(round, cap)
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
		Model:            out.Model,
		PromptName:       out.PromptName,
		PromptVersion:    out.PromptVersion,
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

		if r.plans == nil {
			return fmt.Errorf("plans store is not configured")
		}

		awaiting, err := r.plans.Using(st).StorePlan(ctx, runID, captureID, out.Plan.Summary, proposedCalls(*out.Plan))
		if err != nil {
			return err
		}

		if awaiting {
			next = captures.StatusAwaitingApproval
		}
	case outcomeQuestions:
		if r.clarifications == nil {
			return fmt.Errorf("clarifications store is not configured")
		}

		if len(out.Questions) == 0 {
			return fmt.Errorf("questions outcome requires questions")
		}

		if err := r.clarifications.Using(st).StoreQuestions(ctx, runID, captureID, proposedQuestions(out.Questions)); err != nil {
			return err
		}

		next = captures.StatusClarifying
	case outcomeDone:
		if r.plans == nil {
			return fmt.Errorf("plans store is not configured")
		}

		n, err := r.plans.Using(st).CountDoneImpureCalls(ctx, captureID)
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

	if next != "" {
		if err := r.captures.Using(st).Transition(ctx, captureID, next, reason); err != nil {
			return err
		}
	}

	return nil
}

func proposedCalls(proposed ProposedPlan) []plans.ProposedCall {
	out := make([]plans.ProposedCall, 0, len(proposed.Calls))
	for _, call := range proposed.Calls {
		out = append(out, plans.ProposedCall{
			Server:    call.Server,
			Tool:      call.Tool,
			Arguments: call.Arguments,
			Summary:   call.Summary,
		})
	}

	return out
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
