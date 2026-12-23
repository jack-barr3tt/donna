package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jack-barr3tt/donna/backend/agent/prompts"
	"github.com/jack-barr3tt/donna/backend/agentcontract"
)

func renderThread(thread agentcontract.Thread) (string, error) {
	text, _, err := prompts.Render("thread", threadData(thread))
	return text, err
}

func renderResults(calls []agentcontract.PureCall) (string, error) {
	data := prompts.ResultsData{Calls: make([]prompts.ResultData, 0, len(calls))}
	for _, call := range calls {
		text := call.Result
		if call.Error != "" {
			text = call.Error
		}

		data.Calls = append(data.Calls, prompts.ResultData{
			Server:    call.Server,
			Tool:      call.Tool,
			Text:      text,
			Untrusted: call.Trust == "untrusted",
		})
	}

	out, _, err := prompts.Render("results", data)

	return out, err
}

func threadData(thread agentcontract.Thread) prompts.ThreadData {
	data := prompts.ThreadData{
		Capture: captureData(thread, false),
		Trigger: thread.Trigger,
		Tainted: thread.Tainted,
		Pinned:  pinnedData(thread.Pinned),
		Rounds:  roundData(thread.Rounds),
	}
	if thread.Parent != nil {
		parent := captureData(*thread.Parent, true)
		data.Parent = &parent
	}

	return data
}

func pinnedData(pinned []agentcontract.PinnedMemory) []prompts.PinnedData {
	out := make([]prompts.PinnedData, 0, len(pinned))
	for _, item := range pinned {
		out = append(out, prompts.PinnedData{
			Subject:     item.Subject,
			Content:     item.Content,
			Unconfirmed: !item.Confirmed,
		})
	}

	return out
}

func captureData(thread agentcontract.Thread, parent bool) prompts.CaptureData {
	body := thread.Body
	if body == "" {
		body = "(no text)"
	}

	data := prompts.CaptureData{
		Parent:    parent,
		Clock:     formatClock(thread.CapturedAt, thread.CapturedTZ),
		Source:    thread.Source,
		Trust:     thread.Trust,
		Body:      body,
		Untrusted: thread.Trust == "untrusted",
		Notes:     metadataNotes(thread.Metadata),
		Questions: questionData(thread.Notes),
		Images:    imageData(thread.Images),
		Rounds:    roundData(thread.Rounds),
	}
	if meta := metadataWithoutNotes(thread.Metadata); len(meta) > 0 {
		if encoded, err := json.Marshal(meta); err == nil {
			data.Metadata = string(encoded)
		}
	}

	return data
}

func roundData(rounds []agentcontract.Round) []prompts.RoundData {
	out := make([]prompts.RoundData, 0, len(rounds))
	for _, round := range rounds {
		item := prompts.RoundData{
			Round:   round.Round,
			Trigger: round.Trigger,
			Outcome: round.Outcome,
			Summary: round.Summary,
		}
		for _, step := range round.Steps {
			for _, call := range step.Calls {
				item.PureCalls = append(item.PureCalls, prompts.PureCallData{
					Server:    call.Server,
					Tool:      call.Tool,
					Arguments: compactJSON(call.Arguments),
				})
			}
		}

		if round.Plan != nil {
			plan := prompts.PlanData{Summary: round.Plan.Summary, Status: round.Plan.Status}
			for _, call := range round.Plan.Calls {
				plan.Calls = append(plan.Calls, prompts.PlanCallData{
					Server:       call.Server,
					Tool:         call.Tool,
					Status:       call.Status,
					Summary:      call.Summary,
					Arguments:    compactJSON(call.Arguments),
					Result:       call.Result,
					Error:        call.Error,
					RejectReason: call.RejectReason,
				})
			}

			item.Plan = &plan
		}

		item.Questions = questionData(round.Questions)
		out = append(out, item)
	}

	return out
}

func questionData(questions []agentcontract.Question) []prompts.QuestionData {
	out := make([]prompts.QuestionData, 0, len(questions))
	for _, question := range questions {
		item := prompts.QuestionData{
			Prompt: question.Prompt,
			Kind:   question.Kind,
			Status: question.Status,
		}
		if question.Answer != nil {
			item.Answer = formatAnswer(*question.Answer, question.Options)
		}

		out = append(out, item)
	}

	return out
}

func formatAnswer(answer agentcontract.QuestionAnswer, options []agentcontract.QuestionOption) string {
	if answer.Skipped {
		return "skipped"
	}

	var parts []string

	if len(answer.OptionIDs) > 0 {
		labels := make([]string, 0, len(answer.OptionIDs))
		for _, id := range answer.OptionIDs {
			label := id
			for _, option := range options {
				if option.ID == id {
					label = option.Label
					break
				}
			}

			labels = append(labels, label)
		}

		parts = append(parts, strings.Join(labels, ", "))
	}

	if answer.Value != "" {
		parts = append(parts, answer.Value)
	}

	if answer.Text != "" {
		parts = append(parts, answer.Text)
	}

	return strings.Join(parts, "; ")
}

func formatClock(at time.Time, zone string) string {
	loc := time.UTC

	if zone != "" {
		if loaded, err := time.LoadLocation(zone); err == nil {
			loc = loaded
		}
	}

	local := at.In(loc)

	return fmt.Sprintf("%s (%s)", local.Format("Monday 2006-01-02 15:04"), zone)
}

func metadataNotes(meta map[string]any) []string {
	if meta == nil {
		return nil
	}

	raw, ok := meta["notes"]
	if !ok {
		return nil
	}

	items, ok := raw.([]any)
	if !ok {
		return nil
	}

	var notes []string

	for _, item := range items {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			notes = append(notes, s)
		}
	}

	return notes
}

func metadataWithoutNotes(meta map[string]any) map[string]any {
	if len(meta) == 0 {
		return nil
	}

	out := make(map[string]any, len(meta))
	for k, v := range meta {
		if k == "notes" || k == "images" {
			continue
		}

		out[k] = v
	}

	return out
}

func imageData(images []agentcontract.Image) []prompts.ImageData {
	out := make([]prompts.ImageData, 0, len(images))
	for i, img := range images {
		out = append(out, prompts.ImageData{
			Index:     i + 1,
			TakenAt:   img.TakenAt,
			PlaceName: img.PlaceName,
			Locality:  img.Locality,
			Seen:      len(img.JPEG) > 0,
		})
	}

	return out
}

func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}

	return string(raw)
}

func tokenCount(s string) int {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return 0
	}

	return (n + 3) / 4
}
