package agent

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

const (
	triggerThread = "thread"
	triggerRetry  = "retry"
	triggerReply  = "reply"
)

// LoadThread marks a queued thread as thinking and returns its thread.
// When the turn limit is already reached, it pauses the thread instead.
func (r *Runner) LoadThread(ctx context.Context, threadID uuid.UUID, trigger string) (Thread, error) {
	cap, err := r.threads.Get(ctx, threadID)
	if err != nil {
		return Thread{}, err
	}

	if trigger == "" {
		trigger = triggerThread
	}

	if cap.Status == threads.StatusQueued {
		turns, err := r.plans.TurnsByThread(ctx, threadID)
		if err != nil {
			return Thread{}, err
		}

		if r.maxRounds > 0 && !resetsTurnCount(trigger) && turnsSinceReset(turns) >= r.maxRounds {
			if err := r.threads.Transition(ctx, threadID, threads.StatusPaused, nil); err != nil {
				return Thread{}, err
			}

			cap, err = r.threads.Get(ctx, threadID)
			if err != nil {
				return Thread{}, err
			}

			return Thread{
				ThreadID: cap.ID,
				Status:   string(cap.Status),
				Skip:     true,
			}, nil
		}

		if err := r.threads.Transition(ctx, threadID, threads.StatusThinking, nil); err != nil {
			return Thread{}, err
		}

		cap, err = r.threads.Get(ctx, threadID)
		if err != nil {
			return Thread{}, err
		}
	}

	return r.assembleThread(ctx, cap, trigger, cap.Status != threads.StatusThinking)
}

func (r *Runner) assembleThread(ctx context.Context, cap threads.Thread, trigger string, skip bool) (Thread, error) {
	thread := Thread{
		ThreadID:   cap.ID,
		Source:     cap.Source,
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

	turns, err := r.plans.TurnsByThread(ctx, cap.ID)
	if err != nil {
		return Thread{}, err
	}

	assembled := make([]assembledAgent, 0, len(turns))
	tainted := cap.Trust == "untrusted"

	for _, turn := range turns {
		assembled = append(assembled, assembledAgent{
			messageID: turn.Run.MessageID,
			agent:     threadAgent(turn),
		})

		if turn.Run.Tainted {
			tainted = true
		}
	}

	messages, err := r.threads.ListMessages(ctx, cap.ID)
	if err != nil {
		return Thread{}, err
	}

	thread.Messages = threadMessages(messages, assembled)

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

	if cap.ParentThreadID != nil {
		parent, err := r.threads.Get(ctx, *cap.ParentThreadID)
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

func (r *Runner) threadAttachments(ctx context.Context, cap threads.Thread) ([]Attachment, error) {
	if r.attachments == nil {
		return nil, nil
	}

	rows, err := r.attachments.ListByThreadIDs(ctx, []uuid.UUID{cap.ID})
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

func (r *Runner) threadImages(ctx context.Context, cap threads.Thread) ([]Image, error) {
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

type assembledAgent struct {
	messageID uuid.UUID
	agent     Message
}

func threadAgent(turn plans.Turn) Message {
	item := Message{
		Trigger:   turn.Run.Trigger,
		Outcome:   turn.Run.Outcome,
		Questions: threadQuestions(turn.Questions),
	}
	for _, call := range turn.Calls {
		item.Calls = append(item.Calls, threadCall(call))
	}

	if turn.Plan == nil {
		return item
	}

	item.Plan = &Plan{Summary: turn.Plan.Summary, Status: turn.Plan.Status}

	return item
}

func threadMessages(rows []store.Message, agents []assembledAgent) []Message {
	byID := make(map[uuid.UUID]Message, len(agents))
	for _, agent := range agents {
		byID[agent.messageID] = agent.agent
	}

	out := make([]Message, 0, len(rows))
	for _, row := range rows {
		item := Message{ID: row.ID, Role: row.Role, Body: row.Body, CreatedAt: row.CreatedAt}
		if agent, ok := byID[row.ID]; ok {
			item.Trigger = agent.Trigger
			item.Outcome = agent.Outcome
			item.Calls = agent.Calls
			item.Plan = agent.Plan
			item.Questions = agent.Questions
		}

		out = append(out, item)
	}

	return out
}

func threadQuestions(questions []questions.Question) []Question {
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

func threadCall(call plans.Call) Call {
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

	if call.RejectReason != nil {
		item.RejectReason = *call.RejectReason
	}

	return item
}

func resetsTurnCount(trigger string) bool {
	switch trigger {
	case triggerThread, triggerReply, "undo", "followup":
		return true
	default:
		return false
	}
}

func turnsSinceReset(turns []plans.Turn) int {
	start := 0

	for i, turn := range turns {
		switch turn.Run.Trigger {
		case triggerThread, triggerReply, "undo", "followup":
			start = i
		}
	}

	if len(turns) == 0 {
		return 0
	}

	return len(turns) - start
}
