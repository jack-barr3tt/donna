// Package agent runs the model loop for one capture.
package agent

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	outcomeDone      = "done"
	outcomePlan      = "plan"
	outcomeQuestions = "questions"
	outcomeInvalid   = "invalid"
)

// Limits are the agent.* caps the loop enforces.
type Limits struct {
	MaxCallsPerPlan      int
	MaxQuestionsPerRound int
	ContextMaxTokens     int
}

// Runner works through one capture in turns.
type Runner struct {
	captures       *captures.Service
	plans          *plans.Service
	clarifications *clarifications.Service
	attachments    *attachments.Service
	images         *media.Cache
	vision         func() bool
	db             *store.Store
	reader         tools.Reader
	chat           ChatFunc
	model          func() string
	limits         Limits
	maxRounds      int
}

// Options configures a Runner.
type Options struct {
	Captures       *captures.Service
	Plans          *plans.Service
	Clarifications *clarifications.Service
	Attachments    *attachments.Service
	Images         *media.Cache
	Vision         func() bool
	Store          *store.Store
	Reader         tools.Reader
	Chat           ChatFunc
	Model          func() string
	Limits         Limits
	MaxRounds      int
}

// New returns a runner.
func New(opt Options) *Runner {
	limits := opt.Limits
	if limits.MaxCallsPerPlan <= 0 {
		limits.MaxCallsPerPlan = 10
	}

	if limits.MaxQuestionsPerRound <= 0 {
		limits.MaxQuestionsPerRound = 4
	}

	if limits.ContextMaxTokens <= 0 {
		limits.ContextMaxTokens = 24000
	}

	maxRounds := opt.MaxRounds
	if maxRounds <= 0 {
		maxRounds = 10
	}

	return &Runner{
		captures:       opt.Captures,
		plans:          opt.Plans,
		clarifications: opt.Clarifications,
		attachments:    opt.Attachments,
		images:         opt.Images,
		vision:         opt.Vision,
		db:             opt.Store,
		reader:         opt.Reader,
		chat:           opt.Chat,
		model:          opt.Model,
		limits:         limits,
		maxRounds:      maxRounds,
	}
}

// Run loads the thread and works through turns until the round ends.
func (r *Runner) Run(ctx context.Context, captureID uuid.UUID, trigger string, undoCallID *uuid.UUID) error {
	thread, err := r.LoadThread(ctx, captureID, trigger, undoCallID)
	if err != nil {
		return err
	}

	if thread.Skip {
		return nil
	}

	chat := r.chatClient()
	if chat == nil {
		return fmt.Errorf("%w: chat client is not configured", inference.ErrUnavailable)
	}

	started := time.Now()
	listed := r.listTools()

	threadText, err := renderThread(thread)
	if err != nil {
		return err
	}

	messages := []inference.Message{threadMessage(threadText, thread)}

	tainted := thread.Tainted

	var lastRaw, lastReasoning, promptName, promptVersion string

	doneCalls := doneCallsFrom(thread)

	for {
		schema := turnSchema(schemaOpts{
			maxPlanCalls: r.limits.MaxCallsPerPlan,
			maxQuestions: r.limits.MaxQuestionsPerRound,
			tools:        listed,
		})

		system, version, err := renderAgentPrompt(schema, listed)
		if err != nil {
			return err
		}

		promptName = promptNameAgent
		promptVersion = version

		turnMessages := append([]inference.Message{{Role: "system", Text: system}}, messages...)

		call, err := callModel(ctx, chat, turnMessages, schema)
		if err != nil {
			return err
		}

		lastRaw, lastReasoning = call.raw, call.reasoning

		parsed, valErrs := parseTurn(call.raw)
		if len(valErrs) == 0 {
			valErrs = validateTurn(parsed, validateOpts{
				maxPlanCalls: r.limits.MaxCallsPerPlan,
				maxQuestions: r.limits.MaxQuestionsPerRound,
				tools:        listed,
				doneCalls:    doneCalls,
			})
		}

		if len(valErrs) > 0 {
			repaired, name, repairVersion, err := repairOnce(ctx, chat, turnMessages, schema, call, valErrs)
			if err != nil {
				return err
			}

			lastRaw, lastReasoning = repaired.raw, repaired.reasoning
			promptName, promptVersion = name, repairVersion

			parsed, valErrs = parseTurn(repaired.raw)
			if len(valErrs) == 0 {
				valErrs = validateTurn(parsed, validateOpts{
					maxPlanCalls: r.limits.MaxCallsPerPlan,
					maxQuestions: r.limits.MaxQuestionsPerRound,
					tools:        listed,
					doneCalls:    doneCalls,
				})
			}

			if len(valErrs) > 0 {
				return r.store(ctx, captureID, thread, RoundOutcome{
					Trigger:          triggerOr(thread, trigger),
					Model:            r.modelName(),
					PromptName:       promptName,
					PromptVersion:    promptVersion,
					Tainted:          tainted,
					RawOutput:        encodeRaw(lastRaw, lastReasoning),
					Outcome:          outcomeInvalid,
					ValidationErrors: valErrs,
					LatencyMS:        int(time.Since(started).Milliseconds()),
				})
			}
		}

		switch parsed.Kind {
		case kindPlan:
			plan := &ProposedPlan{Summary: parsed.Summary}
			for _, call := range parsed.Calls {
				plan.Calls = append(plan.Calls, ProposedCall(call))
			}

			return r.store(ctx, captureID, thread, RoundOutcome{
				Trigger:       triggerOr(thread, trigger),
				Model:         r.modelName(),
				PromptName:    promptName,
				PromptVersion: promptVersion,
				Tainted:       tainted,
				RawOutput:     encodeRaw(lastRaw, lastReasoning),
				Outcome:       outcomePlan,
				Summary:       parsed.Summary,
				LatencyMS:     int(time.Since(started).Milliseconds()),
				Plan:          plan,
			})
		case kindQuestions:
			questions := make([]ProposedQuestion, 0, len(parsed.Questions))
			for _, question := range parsed.Questions {
				item := ProposedQuestion{
					ID:     question.ID,
					Prompt: question.Prompt,
					Kind:   question.Kind,
				}
				for _, option := range question.Options {
					item.Options = append(item.Options, QuestionOption(option))
				}

				questions = append(questions, item)
			}

			return r.store(ctx, captureID, thread, RoundOutcome{
				Trigger:       triggerOr(thread, trigger),
				Model:         r.modelName(),
				PromptName:    promptName,
				PromptVersion: promptVersion,
				Tainted:       tainted,
				RawOutput:     encodeRaw(lastRaw, lastReasoning),
				Outcome:       outcomeQuestions,
				LatencyMS:     int(time.Since(started).Milliseconds()),
				Questions:     questions,
			})
		case kindDone:
			return r.store(ctx, captureID, thread, RoundOutcome{
				Trigger:       triggerOr(thread, trigger),
				Model:         r.modelName(),
				PromptName:    promptName,
				PromptVersion: promptVersion,
				Tainted:       tainted,
				RawOutput:     encodeRaw(lastRaw, lastReasoning),
				Outcome:       outcomeDone,
				Summary:       parsed.Summary,
				LatencyMS:     int(time.Since(started).Milliseconds()),
			})
		default:
			return fmt.Errorf("validated turn has unknown kind %q", parsed.Kind)
		}
	}
}

func (r *Runner) store(ctx context.Context, captureID uuid.UUID, thread Thread, out RoundOutcome) error {
	if out.Trigger == "" {
		out.Trigger = thread.Trigger
	}

	if out.UndoCallID == nil {
		out.UndoCallID = thread.UndoCallID
	}

	return r.StoreRound(ctx, captureID, out)
}

func (r *Runner) listTools() []tools.Tool {
	if r.reader == nil {
		return nil
	}

	return r.reader.List()
}

func (r *Runner) chatClient() inference.Chat {
	if r.chat == nil {
		return nil
	}

	return r.chat()
}

func (r *Runner) modelName() string {
	if r.model == nil {
		return ""
	}

	return r.model()
}

func doneCallsFrom(thread Thread) []Call {
	var out []Call

	collect := func(rounds []Round) {
		for _, round := range rounds {
			out = append(out, round.Calls...)
		}
	}
	collect(thread.Rounds)

	if thread.Parent != nil {
		collect(thread.Parent.Rounds)
	}

	return out
}

func threadMessage(text string, thread Thread) inference.Message {
	urls := imageURLs(thread)
	if len(urls) == 0 {
		return inference.Message{Role: "user", Text: text}
	}

	parts := make([]inference.Part, 0, 1+len(urls))
	parts = append(parts, inference.Part{Type: "text", Text: text})

	for _, url := range urls {
		parts = append(parts, inference.Part{Type: "image_url", ImageURL: url})
	}

	return inference.Message{Role: "user", Parts: parts}
}

func imageURLs(thread Thread) []string {
	var out []string
	if thread.Parent != nil {
		out = append(out, imageURLs(*thread.Parent)...)
	}

	for _, img := range thread.Images {
		if len(img.JPEG) == 0 {
			continue
		}

		out = append(out, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(img.JPEG))
	}

	return out
}

func triggerOr(thread Thread, trigger string) string {
	if trigger != "" {
		return trigger
	}

	return thread.Trigger
}
