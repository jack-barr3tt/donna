package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/agent/loop/prompts"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func renderThread(thread Thread, listed []tools.Tool) (string, error) {
	text, _, err := prompts.Render("thread", threadData(thread, listed))
	return text, err
}

func threadData(thread Thread, listed []tools.Tool) prompts.ThreadData {
	data := prompts.ThreadData{
		Opening:    openingData(thread, false, listed),
		Trigger:    thread.Trigger,
		Tainted:    thread.Tainted,
		Unattended: threadUnattended(thread),
		Messages:   conversationData(thread, false, listed),
	}

	if thread.Parent != nil {
		parent := openingData(*thread.Parent, true, listed)
		data.Parent = &parent
	}

	return data
}

const threadMetadataUI = "ui"

func threadUnattended(thread Thread) bool {
	if threadWatchedInChat(thread.Metadata) {
		return false
	}

	if threadWatchedByUser(thread.Trigger) {
		return false
	}

	userTurns := 0

	for _, message := range thread.Messages {
		if message.Role == "user" {
			userTurns++
			if userTurns > 1 {
				return false
			}
		}

		if threadWatchedByUser(message.Trigger) || len(message.Questions) > 0 {
			return false
		}
	}

	for _, round := range thread.Rounds {
		if threadWatchedByUser(round.Trigger) || len(round.Questions) > 0 {
			return false
		}
	}

	return true
}

func threadWatchedByUser(trigger string) bool {
	return trigger == "reply" || trigger == "answer"
}

func threadWatchedInChat(meta map[string]any) bool {
	if meta == nil {
		return false
	}

	ui, ok := meta[threadMetadataUI].(string)

	return ok && ui == "chat"
}

func openingData(thread Thread, parent bool, listed []tools.Tool) prompts.OpeningData {
	data := prompts.OpeningData{
		Parent:      parent,
		Clock:       formatClock(thread.CapturedAt, thread.CapturedTZ),
		Source:      thread.Source,
		Trust:       thread.Trust,
		Untrusted:   thread.Trust == "untrusted",
		Notes:       metadataNotes(thread.Metadata),
		Images:      imageData(thread.Images),
		Attachments: attachmentData(thread.Attachments),
	}
	if parent {
		data.Messages = conversationData(thread, true, listed)
	}

	if meta := metadataWithoutNotes(thread.Metadata); len(meta) > 0 {
		if encoded, err := json.Marshal(meta); err == nil {
			data.Metadata = string(encoded)
		}
	}

	return data
}

func conversationData(thread Thread, compactAll bool, listed []tools.Tool) []prompts.MessageData {
	rounds := roundData(thread.Rounds, compactAll, listed)

	byMessage := make(map[uuid.UUID]prompts.RoundData, len(thread.Rounds))
	for i, round := range thread.Rounds {
		if i < len(rounds) {
			byMessage[round.MessageID] = rounds[i]
		}
	}

	out := make([]prompts.MessageData, 0, len(thread.Messages))
	for _, msg := range thread.Messages {
		body := strings.TrimSpace(msg.Body)
		if body == "" {
			body = "(no text)"
		}

		item := prompts.MessageData{
			Role:      msg.Role,
			Body:      body,
			Untrusted: thread.Trust == "untrusted" && msg.Role != "agent",
		}
		if round, ok := byMessage[msg.ID]; ok {
			copied := round
			item.Round = &copied
		}

		out = append(out, item)
	}

	return out
}

func roundData(rounds []Round, compactAll bool, listed []tools.Tool) []prompts.RoundData {
	out := make([]prompts.RoundData, 0, len(rounds))
	for i, round := range rounds {
		item := prompts.RoundData{
			Round:   round.Round,
			Trigger: round.Trigger,
			Outcome: round.Outcome,
			Summary: round.Summary,
		}

		compact := compactRound(rounds, i, compactAll)
		for _, call := range round.Calls {
			cut := resultCut(call, compact)
			item.Calls = append(item.Calls, prompts.CallData{
				Server:       call.Server,
				Tool:         call.Tool,
				Status:       call.Status,
				Summary:      call.Summary,
				Arguments:    compactJSON(call.Arguments),
				Result:       replayResult(call, compact),
				Error:        call.Error,
				RejectReason: call.RejectReason,
				Cut:          cut,
				Pure:         cut && toolIsPure(listed, call.Server, call.Tool),
			})
		}

		if round.Plan != nil {
			item.Plan = &prompts.PlanData{Summary: round.Plan.Summary, Status: round.Plan.Status}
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
