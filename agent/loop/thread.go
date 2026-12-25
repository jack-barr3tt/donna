package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/agent/loop/prompts"
)

func renderThread(thread Thread) (string, error) {
	text, _, err := prompts.Render("thread", threadData(thread))
	return text, err
}

func renderResults(calls []PureCall) (string, error) {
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

func threadData(thread Thread) prompts.ThreadData {
	data := prompts.ThreadData{
		Capture: captureData(thread, false),
		Trigger: thread.Trigger,
		Tainted: thread.Tainted,
		Pinned:  pinnedData(thread.Pinned),
		Rounds:  roundData(thread.Rounds),
	}
	if thread.UndoCall != nil {
		data.Undo = &prompts.UndoData{
			Server:    thread.UndoCall.Server,
			Tool:      thread.UndoCall.Tool,
			Summary:   thread.UndoCall.Summary,
			Arguments: compactJSON(thread.UndoCall.Arguments),
			Result:    thread.UndoCall.Result,
			Error:     thread.UndoCall.Error,
		}
	}

	if thread.Parent != nil {
		parent := captureData(*thread.Parent, true)
		data.Parent = &parent
	}

	return data
}

func pinnedData(pinned []PinnedMemory) []prompts.PinnedData {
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

func captureData(thread Thread, parent bool) prompts.CaptureData {
	body := thread.Body
	if body == "" {
		body = "(no text)"
	}

	data := prompts.CaptureData{
		Parent:      parent,
		Clock:       formatClock(thread.CapturedAt, thread.CapturedTZ),
		Source:      thread.Source,
		Trust:       thread.Trust,
		Body:        body,
		Untrusted:   thread.Trust == "untrusted",
		Notes:       metadataNotes(thread.Metadata),
		Questions:   questionData(thread.Notes),
		Images:      imageData(thread.Images),
		Attachments: attachmentData(thread.Attachments),
		Rounds:      roundData(thread.Rounds),
	}
	if meta := metadataWithoutNotes(thread.Metadata); len(meta) > 0 {
		if encoded, err := json.Marshal(meta); err == nil {
			data.Metadata = string(encoded)
		}
	}

	return data
}

func roundData(rounds []Round) []prompts.RoundData {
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

func questionData(questions []Question) []prompts.QuestionData {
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

func formatAnswer(answer QuestionAnswer, options []QuestionOption) string {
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

func imageData(images []Image) []prompts.ImageData {
	out := make([]prompts.ImageData, 0, len(images))
	for i, img := range images {
		item := prompts.ImageData{
			Index:     i + 1,
			TakenAt:   img.TakenAt,
			PlaceName: img.PlaceName,
			Locality:  img.Locality,
			Seen:      len(img.JPEG) > 0,
		}
		if img.ID != uuid.Nil {
			item.ID = img.ID.String()
		}

		out = append(out, item)
	}

	return out
}

func attachmentData(atts []Attachment) []prompts.AttachmentData {
	out := make([]prompts.AttachmentData, 0, len(atts))
	for _, att := range atts {
		out = append(out, prompts.AttachmentData{
			ID:          att.ID.String(),
			Kind:        att.Kind,
			ContentType: att.ContentType,
			Purged:      att.Purged,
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
