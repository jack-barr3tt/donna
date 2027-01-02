// Package agent runs the model loop for one thread.
package agent

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/agent/loop/prompts"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	outcomeDone      = "done"
	outcomePlan      = "plan"
	outcomeQuestions = "questions"
	outcomeInvalid   = "invalid"

	contextLimitReason = "This thread is too long to continue. The prompt is over the context token limit."
)

// ErrContextLimit is returned when the rendered thread prompt is over the token budget.
var ErrContextLimit = errors.New("thread exceeds the context token limit")

// Limits are the agent.* caps the loop enforces.
type Limits struct {
	MaxCallsPerPlan     int
	MaxQuestionsPerTurn int
	ContextMaxTokens    int
}

// Runner works through one thread in turns.
type Runner struct {
	threads     *threads.Service
	plans       *plans.Service
	questions   *questions.Service
	attachments *attachments.Service
	images      *media.Cache
	vision      func() bool
	db          *store.Store
	reader      tools.Reader
	chat        ChatFunc
	model       func() string
	hints       HintsFunc
	limits      Limits
	maxTurns    int
}

// Options configures a Runner.
type Options struct {
	Threads     *threads.Service
	Plans       *plans.Service
	Questions   *questions.Service
	Attachments *attachments.Service
	Images      *media.Cache
	Vision      func() bool
	Store       *store.Store
	Reader      tools.Reader
	Chat        ChatFunc
	Model       func() string
	Hints       HintsFunc
	Limits      Limits
	MaxTurns    int
}

// New returns a runner.
func New(opt Options) *Runner {
	limits := opt.Limits
	if limits.MaxCallsPerPlan <= 0 {
		limits.MaxCallsPerPlan = 10
	}

	if limits.MaxQuestionsPerTurn <= 0 {
		limits.MaxQuestionsPerTurn = 4
	}

	if limits.ContextMaxTokens <= 0 {
		limits.ContextMaxTokens = 24000
	}

	maxTurns := opt.MaxTurns
	if maxTurns <= 0 {
		maxTurns = 10
	}

	return &Runner{
		threads:     opt.Threads,
		plans:       opt.Plans,
		questions:   opt.Questions,
		attachments: opt.Attachments,
		images:      opt.Images,
		vision:      opt.Vision,
		db:          opt.Store,
		reader:      opt.Reader,
		chat:        opt.Chat,
		model:       opt.Model,
		hints:       opt.Hints,
		limits:      limits,
		maxTurns:    maxTurns,
	}
}

// Run loads the thread and works through turns until the turn ends.
func (r *Runner) Run(ctx context.Context, threadID uuid.UUID, trigger string) error {
	thread, err := r.LoadThread(ctx, threadID, trigger)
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
	query := hintQuery(thread)
	memoryHints := r.memoryHints(ctx, query)
	recommended := recommendedTools(query, listed)

	tainted := thread.Tainted

	var lastRaw, lastReasoning, promptName, promptVersion string

	doneCalls := doneCallsFrom(thread, listed)

	for {
		schema := turnSchema(schemaOpts{
			maxPlanCalls: r.limits.MaxCallsPerPlan,
			maxQuestions: r.limits.MaxQuestionsPerTurn,
			tools:        listed,
		})

		system, version, err := renderAgentPrompt(schema, listed, recommended)
		if err != nil {
			return err
		}

		promptName = promptNameAgent
		promptVersion = version

		fitted, err := fitThread(thread, listed, system, r.limits.ContextMaxTokens, memoryHints)
		if err != nil {
			if errors.Is(err, ErrContextLimit) {
				reason := contextLimitReason
				if transErr := r.threads.Transition(ctx, threadID, threads.StatusFailed, &reason); transErr != nil {
					return transErr
				}

				return nil
			}

			return err
		}

		messages := []inference.Message{threadMessage(fitted, thread)}
		turnMessages := append([]inference.Message{{Role: "system", Text: system}}, messages...)

		call, err := callModel(inference.WithCall(ctx, inference.PurposeAgentTurn, threadID, uuid.Nil), chat, turnMessages, schema)
		if err != nil {
			return err
		}

		lastRaw, lastReasoning = call.raw, call.reasoning

		parsed, valErrs := parseTurn(call.raw)
		if len(valErrs) == 0 {
			valErrs = validateTurn(parsed, validateOpts{
				maxPlanCalls: r.limits.MaxCallsPerPlan,
				maxQuestions: r.limits.MaxQuestionsPerTurn,
				tools:        listed,
				doneCalls:    doneCalls,
			})
		}

		if len(valErrs) > 0 {
			repaired, name, repairVersion, err := repairOnce(ctx, chat, turnMessages, schema, call, valErrs, threadID)
			if err != nil {
				return err
			}

			lastRaw, lastReasoning = repaired.raw, repaired.reasoning
			promptName, promptVersion = name, repairVersion

			parsed, valErrs = parseTurn(repaired.raw)
			if len(valErrs) == 0 {
				valErrs = validateTurn(parsed, validateOpts{
					maxPlanCalls: r.limits.MaxCallsPerPlan,
					maxQuestions: r.limits.MaxQuestionsPerTurn,
					tools:        listed,
					doneCalls:    doneCalls,
				})
			}

			if len(valErrs) > 0 {
				return r.store(ctx, threadID, thread, TurnOutcome{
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

			return r.store(ctx, threadID, thread, TurnOutcome{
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
			proposed := make([]ProposedQuestion, 0, len(parsed.Questions))
			for _, question := range parsed.Questions {
				item := ProposedQuestion{
					ID:     question.ID,
					Prompt: question.Prompt,
					Kind:   question.Kind,
				}
				for _, option := range question.Options {
					item.Options = append(item.Options, QuestionOption(option))
				}

				proposed = append(proposed, item)
			}

			return r.store(ctx, threadID, thread, TurnOutcome{
				Trigger:       triggerOr(thread, trigger),
				Model:         r.modelName(),
				PromptName:    promptName,
				PromptVersion: promptVersion,
				Tainted:       tainted,
				RawOutput:     encodeRaw(lastRaw, lastReasoning),
				Outcome:       outcomeQuestions,
				LatencyMS:     int(time.Since(started).Milliseconds()),
				Questions:     proposed,
			})
		case kindDone:
			return r.store(ctx, threadID, thread, TurnOutcome{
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

func (r *Runner) store(ctx context.Context, threadID uuid.UUID, thread Thread, out TurnOutcome) error {
	if out.Trigger == "" {
		out.Trigger = thread.Trigger
	}

	return r.StoreTurn(ctx, threadID, out)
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

func doneCallsFrom(thread Thread, listed []tools.Tool) []Call {
	var out []Call

	collect := func(messages []Message, compactAll bool) {
		agentIndex := 0

		for _, msg := range messages {
			if msg.Role != "agent" {
				continue
			}

			compact := compactAgent(messages, agentIndex, compactAll)
			for _, call := range msg.Calls {
				call.ReplayCut = resultCut(call, compact)
				call.Pure = toolIsPure(listed, call.Server, call.Tool)
				out = append(out, call)
			}

			agentIndex++
		}
	}
	collect(thread.Messages, false)

	if thread.Parent != nil {
		collect(thread.Parent.Messages, true)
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

func fitThread(thread Thread, listed []tools.Tool, system string, maxTokens int, memoryHints []string) (string, error) {
	text, _, err := prompts.Render("thread", threadData(thread, listed, memoryHints))
	if err != nil {
		return "", err
	}

	budget := maxTokens - inference.TokenCount(system)
	if budget < 1 {
		budget = 1
	}

	if inference.TokenCount(text) <= budget {
		return text, nil
	}

	return "", fmt.Errorf("%w: %d tokens, limit %d", ErrContextLimit, inference.TokenCount(system)+inference.TokenCount(text), maxTokens)
}
