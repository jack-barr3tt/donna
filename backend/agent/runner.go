// Package agent runs the model loop for one capture (spec §8). Ticket 020
// replaces the placeholder round with turns.
package agent

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/agentcontract"
)

const (
	outcomeDone        = "done"
	placeholderSummary = "The agent loop is not running yet."
	placeholderPrompt  = promptNameTriage
)

// Runner finishes one capture with a placeholder round until ticket 020.
type Runner struct {
	core  agentcontract.Core
	model func() string
}

// Options configures a Runner.
type Options struct {
	Core  agentcontract.Core
	Model func() string
}

// New returns a runner.
func New(opt Options) *Runner {
	return &Runner{core: opt.Core, model: opt.Model}
}

// Run loads the thread and stores a placeholder done round.
func (r *Runner) Run(ctx context.Context, captureID uuid.UUID) error {
	thread, err := r.core.LoadThread(ctx, captureID)
	if err != nil {
		return err
	}
	if thread.Skip {
		return nil
	}

	_, promptVersion, err := renderTriagePrompt(map[string]any{"type": "object"})
	if err != nil {
		return err
	}

	started := time.Now()
	return r.core.StoreRound(ctx, captureID, agentcontract.RoundOutcome{
		Model:         r.modelName(),
		PromptName:    placeholderPrompt,
		PromptVersion: promptVersion,
		Outcome:       outcomeDone,
		Summary:       placeholderSummary,
		LatencyMS:     int(time.Since(started).Milliseconds()),
	})
}

func (r *Runner) modelName() string {
	if r.model == nil {
		return ""
	}
	return r.model()
}
