package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

// ListThreads returns threads in [since, until), newest first.
func (s *Server) ListThreads(c fiber.Ctx, params ListThreadsParams) error {
	limit, err := parseListLimit(params.Limit)
	if err != nil {
		return err
	}

	after, err := listCursor[store.ThreadAfter](params.Cursor)
	if err != nil {
		return err
	}

	var status *string

	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}

	caps, err := s.threads.List(c.Context(), params.Since, params.Until, status, limit+1, after)
	if err != nil {
		if errors.Is(err, threads.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	total, err := s.threads.Count(c.Context(), params.Since, params.Until, status)
	if err != nil {
		if errors.Is(err, threads.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	caps, cursor, err := pageAfter(caps, limit, func(cap threads.Thread) any {
		return store.ThreadAfter{CapturedAt: cap.CapturedAt, CreatedAt: cap.CreatedAt, ID: cap.ID}
	})
	if err != nil {
		return err
	}

	ids := make([]uuid.UUID, 0, len(caps))
	for _, cap := range caps {
		ids = append(ids, cap.ID)
	}

	openings, err := s.threads.ListOpeningBodies(c.Context(), ids)
	if err != nil {
		return err
	}

	out := make([]apitypes.ThreadListItem, 0, len(caps))
	for _, cap := range caps {
		item := apitypes.ThreadListItem{
			Id:         openapi_types.UUID(cap.ID),
			Status:     string(cap.Status),
			CapturedAt: cap.CapturedAt,
			CapturedTz: cap.CapturedTZ,
			CreatedAt:  cap.CreatedAt,
			UpdatedAt:  cap.UpdatedAt,
			ResolvedAt: cap.ResolvedAt,
			Opening:    openings[cap.ID],
		}
		if s.threadSummaries {
			item.Summary = cap.Summary
		}

		out = append(out, item)
	}

	return c.Status(http.StatusOK).JSON(apitypes.ThreadList{
		Threads: out,
		Total:   total,
		Cursor:  cursor,
	})
}

// CreateThread inserts a thread or returns the existing one for the same ID.
func (s *Server) CreateThread(c fiber.Ctx) error {
	var req apitypes.CreateThreadRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	in := threads.CreateInput{
		Source:     req.Source,
		CapturedAt: req.CapturedAt,
		CapturedTZ: req.CapturedTz,
	}
	if req.Trust != nil {
		in.Trust = string(*req.Trust)
	}

	if req.Id != nil {
		in.ID = uuid.UUID(*req.Id)
	}

	if req.Body != nil {
		in.Body = *req.Body
	}

	if req.Metadata != nil {
		in.Metadata = *req.Metadata
	}

	if req.TranscriptSource != nil {
		src := string(*req.TranscriptSource)
		in.TranscriptSource = &src
	}

	if req.Attachments != nil {
		for _, att := range *req.Attachments {
			item := threads.Attachment{
				Kind:        string(att.Kind),
				ContentType: att.ContentType,
			}
			if att.Id != nil {
				item.ID = uuid.UUID(*att.Id)
			}

			in.Attachments = append(in.Attachments, item)
		}
	}

	cap, created, err := s.threads.Create(c.Context(), in)
	if err != nil {
		if errors.Is(err, threads.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}

	return c.Status(status).JSON(apitypes.ThreadID{Id: openapi_types.UUID(cap.ID)})
}

// GetThread returns one thread.
func (s *Server) GetThread(c fiber.Ctx, id ThreadId) error {
	cap, err := s.threads.Get(c.Context(), uuid.UUID(id))
	if err != nil {
		if errors.Is(err, threads.ErrNotFound) {
			return fiber.NewError(http.StatusNotFound, "thread not found")
		}

		return err
	}

	detail, err := s.threadDetail(c.Context(), cap)
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(detail)
}

// RetryThread queues a failed thread for the agent again.
func (s *Server) RetryThread(c fiber.Ctx, id ThreadId) error {
	cap, err := s.threads.Retry(c.Context(), uuid.UUID(id))
	if err != nil {
		switch {
		case errors.Is(err, threads.ErrNotFound):
			return fiber.NewError(http.StatusNotFound, "thread not found")
		case errors.Is(err, threads.ErrIllegalTransition):
			return fiber.NewError(http.StatusConflict, err.Error())
		default:
			return err
		}
	}

	return c.Status(http.StatusOK).JSON(apitypes.ThreadID{Id: openapi_types.UUID(cap.ID)})
}

func (s *Server) threadDetail(ctx context.Context, cap threads.Thread) (apitypes.Thread, error) {
	listed, err := s.threadJSON(ctx, cap)
	if err != nil {
		return apitypes.Thread{}, err
	}

	detail := listed
	detail.Messages = []apitypes.Message{}
	detail.Followups = []apitypes.Followup{}
	detail.Tainted = cap.Trust == "untrusted"

	if s.followups != nil {
		items, err := s.followups.ListByParent(ctx, cap.ID)
		if err != nil {
			return apitypes.Thread{}, err
		}

		detail.Followups = followupsByParent(items)
	}

	turnsByMessage := map[uuid.UUID]plans.Turn{}

	if s.plans != nil {
		turns, err := s.plans.TurnsByThread(ctx, cap.ID)
		if err != nil {
			return apitypes.Thread{}, err
		}

		for _, turn := range turns {
			turnsByMessage[turn.Message.ID] = turn
		}

		tainted, err := s.plans.EffectiveTaint(ctx, cap.ID)
		if err != nil {
			return apitypes.Thread{}, err
		}

		detail.Tainted = tainted
	}

	messages, err := s.threads.ListMessages(ctx, cap.ID)
	if err != nil {
		return apitypes.Thread{}, err
	}

	for _, message := range messages {
		item := apitypes.Message{
			Id:        openapi_types.UUID(message.ID),
			ThreadId:  openapi_types.UUID(message.ThreadID),
			Role:      apitypes.MessageRole(message.Role),
			Body:      message.Body,
			CreatedAt: message.CreatedAt,
		}
		if message.Trigger != "" {
			trigger := message.Trigger
			item.Trigger = &trigger
		}

		if message.Outcome != "" {
			outcome := message.Outcome
			item.Outcome = &outcome
		}

		if message.Role == store.MessageRoleAgent {
			tainted := message.Tainted
			item.Tainted = &tainted
		}

		if turn, ok := turnsByMessage[message.ID]; ok {
			questions := make([]apitypes.Question, 0, len(turn.Questions))
			for _, question := range turn.Questions {
				questions = append(questions, toAPIQuestion(question))
			}

			item.Questions = &questions

			calls := make([]apitypes.ToolCall, 0, len(turn.Calls))
			for _, call := range turn.Calls {
				calls = append(calls, toAPIToolCall(call))
			}

			item.Calls = &calls

			if turn.Plan != nil {
				plan := toAPIMessagePlan(*turn.Plan)
				item.Plan = &plan
			}
		}

		detail.Messages = append(detail.Messages, item)
	}

	return detail, nil
}

func toAPIMessagePlan(plan plans.Plan) apitypes.MessagePlan {
	return apitypes.MessagePlan{
		ThreadId:  openapi_types.UUID(plan.ThreadID),
		CreatedAt: plan.CreatedAt,
		Id:        openapi_types.UUID(plan.ID),
		MessageId: openapi_types.UUID(plan.MessageID),
		Status:    plan.Status,
		Summary:   plan.Summary,
		UpdatedAt: plan.UpdatedAt,
	}
}

func toAPIToolCall(call plans.Call) apitypes.ToolCall {
	return apitypes.ToolCall{
		Arguments:    decodeArgs(call.Arguments),
		ThreadId:     openapi_types.UUID(call.ThreadID),
		CreatedAt:    call.CreatedAt,
		DecidedAt:    call.DecidedAt,
		DecidedBy:    call.DecidedBy,
		Error:        call.Error,
		ExecutedAt:   call.ExecutedAt,
		Id:           openapi_types.UUID(call.ID),
		PlanId:       openapi_types.UUID(call.PlanID),
		Position:     call.Position,
		RejectReason: call.RejectReason,
		Result:       call.Result,
		Server:       call.Server,
		Status:       call.Status,
		Summary:      call.Summary,
		Tool:         call.Tool,
		UpdatedAt:    call.UpdatedAt,
	}
}

func decodeArgs(raw json.RawMessage) map[string]any {
	args := map[string]any{}

	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &args)
	}

	return args
}

func toAPIQuestion(question questions.Question) apitypes.Question {
	out := apitypes.Question{
		ThreadId:  openapi_types.UUID(question.ThreadID),
		CreatedAt: question.CreatedAt,
		Id:        openapi_types.UUID(question.ID),
		Kind:      question.Kind,
		MessageId: openapi_types.UUID(question.MessageID),
		Position:  question.Position,
		Prompt:    question.Prompt,
		Status:    question.Status,
		UpdatedAt: question.UpdatedAt,
	}

	if len(question.Options) > 0 {
		options := make([]apitypes.QuestionOption, 0, len(question.Options))
		for _, option := range question.Options {
			item := apitypes.QuestionOption{Id: option.ID, Label: option.Label}
			if option.URL != "" {
				url := option.URL
				item.Url = &url
			}

			options = append(options, item)
		}

		out.Options = &options
	}

	if question.Answer != nil {
		answer := apitypes.QuestionAnswer{
			AnsweredAt: question.Answer.AnsweredAt,
			QuestionId: openapi_types.UUID(question.Answer.QuestionID),
			Id:         openapi_types.UUID(question.Answer.ID),
			OptionIds:  question.Answer.OptionIDs,
			ReceivedAt: question.Answer.ReceivedAt,
			Skipped:    question.Answer.Skipped,
			Text:       question.Answer.Text,
			Value:      question.Answer.Value,
		}
		if answer.OptionIds == nil {
			answer.OptionIds = []string{}
		}

		out.Answer = &answer
	}

	return out
}

func (s *Server) threadJSON(ctx context.Context, cap threads.Thread) (apitypes.Thread, error) {
	byThread, err := s.attachmentsByThread(ctx, []uuid.UUID{cap.ID})
	if err != nil {
		return apitypes.Thread{}, err
	}

	out := toAPIThread(cap, byThread[cap.ID])
	if !s.threadSummaries {
		out.Summary = nil
	}

	return out, nil
}

func (s *Server) attachmentsByThread(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]apitypes.AttachmentMeta, error) {
	out := make(map[uuid.UUID][]apitypes.AttachmentMeta, len(ids))
	if s.attachments == nil || len(ids) == 0 {
		return out, nil
	}

	items, err := s.attachments.ListByThreadIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		out[item.ThreadID] = append(out[item.ThreadID], toAPIAttachment(item))
	}

	return out, nil
}

func toAPIThread(cap threads.Thread, atts []apitypes.AttachmentMeta) apitypes.Thread {
	out := apitypes.Thread{
		CapturedAt:       cap.CapturedAt,
		CapturedTz:       cap.CapturedTZ,
		CreatedAt:        cap.CreatedAt,
		Followups:        []apitypes.Followup{},
		Id:               openapi_types.UUID(cap.ID),
		Messages:         []apitypes.Message{},
		Metadata:         cap.Metadata,
		ResolvedAt:       cap.ResolvedAt,
		Source:           cap.Source,
		Status:           string(cap.Status),
		StatusReason:     cap.StatusReason,
		Summary:          cap.Summary,
		Tainted:          cap.Trust == "untrusted",
		TranscriptSource: cap.TranscriptSource,
		Trust:            cap.Trust,
		UpdatedAt:        cap.UpdatedAt,
	}
	if cap.ParentThreadID != nil {
		id := openapi_types.UUID(*cap.ParentThreadID)
		out.ParentThreadId = &id
	}

	if out.Metadata == nil {
		out.Metadata = map[string]any{}
	}

	if atts == nil {
		atts = []apitypes.AttachmentMeta{}
	}

	out.Attachments = &atts

	return out
}

func toAPIAttachment(att attachments.Attachment) apitypes.AttachmentMeta {
	out := apitypes.AttachmentMeta{
		Bytes:       att.Bytes,
		ThreadId:    openapi_types.UUID(att.ThreadID),
		ContentType: att.ContentType,
		Height:      att.Height,
		Id:          openapi_types.UUID(att.ID),
		Kind:        apitypes.AttachmentMetaKind(att.Kind),
		PurgedAt:    att.PurgedAt,
		Sha256:      att.SHA256,
		UploadedAt:  att.UploadedAt,
		Width:       att.Width,
	}

	return out
}
