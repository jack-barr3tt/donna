package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	triggerCapture = "capture"
	triggerRetry   = "retry"
	triggerRequeue = "requeue"
)

// LoadThread marks a queued capture as triaging and returns its thread.
// When the round limit is already reached, it pauses the capture instead.
func (r *Runner) LoadThread(ctx context.Context, captureID uuid.UUID, trigger string, undoCallID *uuid.UUID) (Thread, error) {
	cap, err := r.captures.Get(ctx, captureID)
	if err != nil {
		return Thread{}, err
	}

	if trigger == "" {
		trigger = triggerCapture
	}

	if cap.Status == captures.StatusQueued {
		rounds, err := r.plans.RoundsByCapture(ctx, captureID)
		if err != nil {
			return Thread{}, err
		}

		if r.maxRounds > 0 && !resetsRoundCount(trigger) && roundsSinceReset(rounds) >= r.maxRounds {
			reason := fmt.Sprintf("Paused after %d rounds. Continue to keep going.", r.maxRounds)
			if err := r.captures.Transition(ctx, captureID, captures.StatusPaused, &reason); err != nil {
				return Thread{}, err
			}

			cap, err = r.captures.Get(ctx, captureID)
			if err != nil {
				return Thread{}, err
			}

			return Thread{
				CaptureID: cap.ID,
				Status:    string(cap.Status),
				Skip:      true,
			}, nil
		}

		if err := r.captures.Transition(ctx, captureID, captures.StatusTriaging, nil); err != nil {
			return Thread{}, err
		}

		cap, err = r.captures.Get(ctx, captureID)
		if err != nil {
			return Thread{}, err
		}
	}

	thread, err := r.assembleThread(ctx, cap, trigger, cap.Status != captures.StatusTriaging)
	if err != nil {
		return Thread{}, err
	}

	if undoCallID != nil {
		thread.UndoCallID = undoCallID
		if err := r.attachUndoCall(ctx, &thread, *undoCallID); err != nil {
			return Thread{}, err
		}
	}

	return thread, nil
}

func (r *Runner) assembleThread(ctx context.Context, cap captures.Capture, trigger string, skip bool) (Thread, error) {
	thread := Thread{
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

	rounds, err := r.plans.RoundsByCapture(ctx, cap.ID)
	if err != nil {
		return Thread{}, err
	}

	thread.Rounds = make([]Round, 0, len(rounds))
	tainted := cap.Trust == "untrusted"

	for _, round := range rounds {
		item := threadRound(round)
		thread.Rounds = append(thread.Rounds, item)

		if round.Run.Tainted {
			tainted = true
		}
	}

	if r.clarifications != nil {
		notes, err := r.clarifications.CaptureNotes(ctx, cap.ID)
		if err != nil {
			return Thread{}, err
		}

		thread.Notes = threadQuestions(notes)
	}

	pinned, err := r.pinnedMemories(ctx)
	if err != nil {
		return Thread{}, err
	}

	thread.Pinned = pinned

	images, err := r.threadImages(ctx, cap)
	if err != nil {
		return Thread{}, err
	}

	thread.Images = images

	atts, err := r.threadAttachments(ctx, cap)
	if err != nil {
		return Thread{}, err
	}

	thread.Attachments = atts

	if cap.ParentCaptureID != nil {
		parent, err := r.captures.Get(ctx, *cap.ParentCaptureID)
		if err != nil {
			return Thread{}, err
		}

		parentThread, err := r.assembleThread(ctx, parent, "", false)
		if err != nil {
			return Thread{}, err
		}

		thread.Parent = &parentThread
		if parentThread.Tainted {
			tainted = true
		}
	}

	thread.Tainted = tainted

	return thread, nil
}

func (r *Runner) attachUndoCall(ctx context.Context, thread *Thread, callID uuid.UUID) error {
	if r.db == nil {
		return fmt.Errorf("store is not configured")
	}

	call, err := r.db.GetToolCall(ctx, callID)
	if err != nil {
		return fmt.Errorf("load undo call: %w", err)
	}

	item := Call{
		Server:    call.Server,
		Tool:      call.Tool,
		Arguments: call.Arguments,
		Summary:   call.Summary,
		Status:    call.Status,
	}
	if call.Result != nil {
		item.Result = *call.Result
	}

	if call.Error != nil {
		item.Error = *call.Error
	}

	thread.UndoCall = &item

	return nil
}

func (r *Runner) pinnedMemories(ctx context.Context) ([]PinnedMemory, error) {
	if r.db == nil {
		return nil, nil
	}

	rows, err := r.db.ListPinnedMemories(ctx)
	if err != nil {
		return nil, err
	}

	fitted := fitPinned(rows, r.pinnedBudget)

	out := make([]PinnedMemory, 0, len(fitted))
	for _, item := range fitted {
		out = append(out, PinnedMemory{
			ID:        item.ID,
			Subject:   item.Subject,
			Content:   item.Content,
			Tags:      item.Tags,
			Confirmed: item.Confirmed,
		})
	}

	return out, nil
}

func fitPinned(all []store.Memory, budget int) []store.Memory {
	var (
		out   []store.Memory
		used  int
		first = true
	)

	for _, m := range all {
		cost := inference.TokenCount(pinnedText(m))
		if !first && used+cost > budget {
			break
		}

		if first && cost > budget {
			m.Content = cutRunes(m.Content, budget*4)
			out = append(out, m)

			break
		}

		out = append(out, m)
		used += cost
		first = false
	}

	return out
}

func pinnedText(m store.Memory) string {
	return strings.TrimSpace(m.Subject + " " + m.Content + " " + strings.Join(m.Tags, " "))
}

func cutRunes(s string, keep int) string {
	runes := []rune(s)
	if keep >= len(runes) {
		return s
	}

	if keep < 0 {
		keep = 0
	}

	return string(runes[:keep])
}

func (r *Runner) threadAttachments(ctx context.Context, cap captures.Capture) ([]Attachment, error) {
	if r.attachments == nil {
		return nil, nil
	}

	rows, err := r.attachments.ListByCaptureIDs(ctx, []uuid.UUID{cap.ID})
	if err != nil {
		return nil, err
	}

	out := make([]Attachment, 0, len(rows))
	for _, row := range rows {
		out = append(out, Attachment{
			ID:          row.ID,
			Kind:        row.Kind,
			ContentType: row.ContentType,
			Purged:      row.PurgedAt != nil,
		})
	}

	return out, nil
}

func (r *Runner) threadImages(ctx context.Context, cap captures.Capture) ([]Image, error) {
	if r.attachments == nil {
		return nil, nil
	}

	atts, err := r.attachments.ListImages(ctx, cap.ID)
	if err != nil {
		return nil, err
	}

	if len(atts) == 0 {
		return nil, nil
	}

	meta := imageMetadata(cap.Metadata)
	vision := r.vision != nil && r.vision()
	out := make([]Image, 0, len(atts))

	for i, att := range atts {
		item := Image{ID: att.ID}
		if i < len(meta) {
			item.TakenAt = meta[i].TakenAt
			item.PlaceName = meta[i].PlaceName
			item.Locality = meta[i].Locality
		}

		if vision && r.images != nil && att.UploadedAt != nil && att.PurgedAt == nil {
			jpegBytes, err := r.prepareImage(ctx, att.ID)
			if err == nil {
				item.JPEG = jpegBytes
			}
		}

		out = append(out, item)
	}

	return out, nil
}

func (r *Runner) prepareImage(ctx context.Context, id uuid.UUID) ([]byte, error) {
	_, body, err := r.attachments.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()

	return r.images.Prepare(body)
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

func threadRound(round plans.Round) Round {
	item := Round{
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

	plan := Plan{Summary: round.Plan.Summary, Status: round.Plan.Status}
	for _, call := range round.Plan.Calls {
		converted := Call{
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

func threadQuestions(questions []clarifications.Question) []Question {
	out := make([]Question, 0, len(questions))
	for _, question := range questions {
		item := Question{
			ID:     question.ID,
			Prompt: question.Prompt,
			Kind:   question.Kind,
			Status: question.Status,
		}
		for _, option := range question.Options {
			item.Options = append(item.Options, QuestionOption{
				ID:    option.ID,
				Label: option.Label,
				URL:   option.URL,
			})
		}

		if question.Answer != nil {
			answer := QuestionAnswer{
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

func decodeSteps(raw json.RawMessage) []PureTurn {
	if len(raw) == 0 {
		return nil
	}

	var turns []PureTurn
	if err := json.Unmarshal(raw, &turns); err == nil {
		return turns
	}

	var generic []map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil
	}

	out := make([]PureTurn, 0, len(generic))
	for _, item := range generic {
		b, err := json.Marshal(item)
		if err != nil {
			continue
		}

		var turn PureTurn
		if err := json.Unmarshal(b, &turn); err != nil {
			continue
		}

		out = append(out, turn)
	}

	return out
}

func resetsRoundCount(trigger string) bool {
	switch trigger {
	case triggerCapture, triggerRequeue, "undo", "followup":
		return true
	default:
		return false
	}
}

func roundsSinceReset(rounds []plans.Round) int {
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
