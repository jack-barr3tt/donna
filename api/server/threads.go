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

	out := make([]apitypes.Thread, 0, len(caps))
	for _, cap := range caps {
		detail, err := s.threadDetail(c.Context(), cap)
		if err != nil {
			return err
		}

		out = append(out, detail)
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
	detail.Rounds = []apitypes.AgentRound{}
	detail.Notes = []apitypes.Question{}
	detail.Followups = []apitypes.Followup{}
	detail.Tainted = cap.Trust == "untrusted"

	if s.followups != nil {
		items, err := s.followups.ListByParent(ctx, cap.ID)
		if err != nil {
			return apitypes.Thread{}, err
		}

		detail.Followups = followupsByParent(items)
	}

	if s.plans == nil {
		return detail, nil
	}

	rounds, err := s.plans.RoundsByThread(ctx, cap.ID)
	if err != nil {
		return apitypes.Thread{}, err
	}

	for _, round := range rounds {
		detail.Rounds = append(detail.Rounds, toAPIRound(round))
	}

	tainted, err := s.plans.EffectiveTaint(ctx, cap.ID)
	if err != nil {
		return apitypes.Thread{}, err
	}

	detail.Tainted = tainted

	if s.questions != nil {
		notes, err := s.questions.ThreadNotes(ctx, cap.ID)
		if err != nil {
			return apitypes.Thread{}, err
		}

		for _, note := range notes {
			detail.Notes = append(detail.Notes, toAPIQuestion(note))
		}
	}

	return detail, nil
}

func toAPIRound(round plans.Round) apitypes.AgentRound {
	run := round.Run

	out := apitypes.AgentRound{
		Calls:     []apitypes.ToolCall{},
		ThreadId:  openapi_types.UUID(run.ThreadID),
		CreatedAt: run.CreatedAt,
		Id:        openapi_types.UUID(run.ID),
		Round:     run.Round,
		Tainted:   run.Tainted,
		Trigger:   run.Trigger,
	}
	if run.LatencyMS != 0 {
		ms := run.LatencyMS
		out.LatencyMs = &ms
	}

	if run.Model != "" {
		model := run.Model
		out.Model = &model
	}

	if run.Outcome != "" {
		outcome := run.Outcome
		out.Outcome = &outcome
	}

	if run.Summary != "" {
		summary := run.Summary
		out.Summary = &summary
	}

	if run.PromptName != "" {
		name := run.PromptName
		out.PromptName = &name
	}

	if run.PromptVersion != "" {
		version := run.PromptVersion
		out.PromptVersion = &version
	}

	for _, call := range round.Calls {
		out.Calls = append(out.Calls, toAPIToolCall(call))
	}

	if round.Plan != nil {
		plan := toAPIRoundPlan(*round.Plan)
		out.Plan = &plan
	}

	out.Questions = make([]apitypes.Question, 0, len(round.Questions))
	for _, question := range round.Questions {
		out.Questions = append(out.Questions, toAPIQuestion(question))
	}

	if len(run.ValidationErrors) > 0 {
		var errs []string
		if err := json.Unmarshal(run.ValidationErrors, &errs); err == nil {
			out.ValidationErrors = &errs
		}
	}

	return out
}

func toAPIPlan(plan plans.Plan) apitypes.Plan {
	calls := make([]apitypes.ToolCall, 0, len(plan.Calls))
	for _, call := range plan.Calls {
		calls = append(calls, toAPIToolCall(call))
	}

	return apitypes.Plan{
		Calls:     calls,
		ThreadId:  openapi_types.UUID(plan.ThreadID),
		CreatedAt: plan.CreatedAt,
		Id:        openapi_types.UUID(plan.ID),
		RunId:     openapi_types.UUID(plan.RunID),
		Status:    plan.Status,
		Summary:   plan.Summary,
		UpdatedAt: plan.UpdatedAt,
	}
}

func toAPIRoundPlan(plan plans.Plan) apitypes.RoundPlan {
	return apitypes.RoundPlan{
		ThreadId:  openapi_types.UUID(plan.ThreadID),
		CreatedAt: plan.CreatedAt,
		Id:        openapi_types.UUID(plan.ID),
		RunId:     openapi_types.UUID(plan.RunID),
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
		RunId:        openapi_types.UUID(call.RunID),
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
		Position:  question.Position,
		Prompt:    question.Prompt,
		Status:    question.Status,
		UpdatedAt: question.UpdatedAt,
	}
	if question.RunID != nil {
		id := openapi_types.UUID(*question.RunID)
		out.RunId = &id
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
		Body:             cap.Body,
		CapturedAt:       cap.CapturedAt,
		CapturedTz:       cap.CapturedTZ,
		CreatedAt:        cap.CreatedAt,
		Followups:        []apitypes.Followup{},
		Id:               openapi_types.UUID(cap.ID),
		Metadata:         cap.Metadata,
		Notes:            []apitypes.Question{},
		ResolvedAt:       cap.ResolvedAt,
		Rounds:           []apitypes.AgentRound{},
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
	return apitypes.AttachmentMeta{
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
}
