package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/plans"
)

// ListCaptures returns captures in [since, until), oldest first.
func (s *Server) ListCaptures(c fiber.Ctx, params ListCapturesParams) error {
	caps, err := s.captures.List(c.Context(), params.Since, params.Until)
	if err != nil {
		if errors.Is(err, captures.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	ids := make([]uuid.UUID, 0, len(caps))
	for _, cap := range caps {
		ids = append(ids, cap.ID)
	}

	byCapture, err := s.attachmentsByCapture(c, ids)
	if err != nil {
		return err
	}

	out := make([]apitypes.Capture, 0, len(caps))
	for _, cap := range caps {
		out = append(out, toAPICapture(cap, byCapture[cap.ID]))
	}

	return c.Status(http.StatusOK).JSON(out)
}

// CreateCapture inserts a capture or returns the existing one for the same ID.
func (s *Server) CreateCapture(c fiber.Ctx) error {
	var req apitypes.CreateCaptureRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	in := captures.CreateInput{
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
			item := captures.Attachment{
				Kind:        string(att.Kind),
				ContentType: att.ContentType,
			}
			if att.Id != nil {
				item.ID = uuid.UUID(*att.Id)
			}

			in.Attachments = append(in.Attachments, item)
		}
	}

	cap, created, err := s.captures.Create(c.Context(), in)
	if err != nil {
		if errors.Is(err, captures.ErrInvalid) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}

	listed, err := s.captureJSON(c, cap)
	if err != nil {
		return err
	}

	return c.Status(status).JSON(listed)
}

// GetCapture returns one capture.
func (s *Server) GetCapture(c fiber.Ctx, id CaptureId) error {
	cap, err := s.captures.Get(c.Context(), uuid.UUID(id))
	if err != nil {
		if errors.Is(err, captures.ErrNotFound) {
			return fiber.NewError(http.StatusNotFound, "capture not found")
		}

		return err
	}

	listed, err := s.captureJSON(c, cap)
	if err != nil {
		return err
	}

	detail, err := s.captureDetail(c, listed)
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(detail)
}

// RetryCapture requeues a failed capture.
func (s *Server) RetryCapture(c fiber.Ctx, id CaptureId) error {
	cap, err := s.captures.Retry(c.Context(), uuid.UUID(id))
	if err != nil {
		switch {
		case errors.Is(err, captures.ErrNotFound):
			return fiber.NewError(http.StatusNotFound, "capture not found")
		case errors.Is(err, captures.ErrIllegalTransition):
			return fiber.NewError(http.StatusConflict, err.Error())
		default:
			return err
		}
	}

	listed, err := s.captureJSON(c, cap)
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(listed)
}

func (s *Server) captureDetail(c fiber.Ctx, cap apitypes.Capture) (apitypes.CaptureDetail, error) {
	detail := apitypes.CaptureDetail{
		Attachments:      cap.Attachments,
		Body:             cap.Body,
		CapturedAt:       cap.CapturedAt,
		CapturedTz:       cap.CapturedTz,
		CreatedAt:        cap.CreatedAt,
		Id:               cap.Id,
		Metadata:         cap.Metadata,
		ParentCaptureId:  cap.ParentCaptureId,
		ResolvedAt:       cap.ResolvedAt,
		Rounds:           []apitypes.AgentRound{},
		Source:           cap.Source,
		Status:           cap.Status,
		StatusReason:     cap.StatusReason,
		Tainted:          cap.Trust == "untrusted",
		TranscriptSource: cap.TranscriptSource,
		Trust:            cap.Trust,
		UpdatedAt:        cap.UpdatedAt,
		Notes:            []apitypes.Clarification{},
		Followups:        []apitypes.Followup{},
	}

	id := uuid.UUID(cap.Id)
	if s.followups != nil {
		items, err := s.followups.ListByParent(c.Context(), id)
		if err != nil {
			return apitypes.CaptureDetail{}, err
		}

		detail.Followups = followupsByParent(items)
	}

	if s.plans == nil {
		return detail, nil
	}

	rounds, err := s.plans.RoundsByCapture(c.Context(), id)
	if err != nil {
		return apitypes.CaptureDetail{}, err
	}

	for _, round := range rounds {
		detail.Rounds = append(detail.Rounds, toAPIRound(round))
	}

	tainted, err := s.plans.EffectiveTaint(c.Context(), id)
	if err != nil {
		return apitypes.CaptureDetail{}, err
	}

	detail.Tainted = tainted

	if s.clarifications != nil {
		notes, err := s.clarifications.CaptureNotes(c.Context(), id)
		if err != nil {
			return apitypes.CaptureDetail{}, err
		}

		for _, note := range notes {
			detail.Notes = append(detail.Notes, toAPIClarification(note))
		}
	}

	return detail, nil
}

func toAPIRound(round plans.Round) apitypes.AgentRound {
	run := round.Run

	out := apitypes.AgentRound{
		CaptureId: openapi_types.UUID(run.CaptureID),
		CreatedAt: run.CreatedAt,
		Id:        openapi_types.UUID(run.ID),
		Round:     run.Round,
		Steps:     decodeSteps(run.Steps),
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

	if round.Plan != nil {
		plan := toAPIPlan(*round.Plan)
		out.Plan = &plan
	}

	out.Questions = make([]apitypes.Clarification, 0, len(round.Questions))
	for _, question := range round.Questions {
		out.Questions = append(out.Questions, toAPIClarification(question))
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
		CaptureId: openapi_types.UUID(plan.CaptureID),
		CreatedAt: plan.CreatedAt,
		Id:        openapi_types.UUID(plan.ID),
		RunId:     openapi_types.UUID(plan.RunID),
		Status:    plan.Status,
		Summary:   plan.Summary,
		UpdatedAt: plan.UpdatedAt,
	}
}

func toAPIToolCall(call plans.Call) apitypes.ToolCall {
	args := map[string]any{}
	if len(call.Arguments) > 0 {
		_ = json.Unmarshal(call.Arguments, &args)
	}

	return apitypes.ToolCall{
		Arguments:    args,
		CaptureId:    openapi_types.UUID(call.CaptureID),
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

func toAPIClarification(question clarifications.Question) apitypes.Clarification {
	out := apitypes.Clarification{
		CaptureId: openapi_types.UUID(question.CaptureID),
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
		options := make([]apitypes.ClarificationOption, 0, len(question.Options))
		for _, option := range question.Options {
			item := apitypes.ClarificationOption{Id: option.ID, Label: option.Label}
			if option.URL != "" {
				url := option.URL
				item.Url = &url
			}

			options = append(options, item)
		}

		out.Options = &options
	}

	if question.Answer != nil {
		answer := apitypes.ClarificationAnswer{
			AnsweredAt:      question.Answer.AnsweredAt,
			ClarificationId: openapi_types.UUID(question.Answer.ClarificationID),
			Id:              openapi_types.UUID(question.Answer.ID),
			OptionIds:       question.Answer.OptionIDs,
			ReceivedAt:      question.Answer.ReceivedAt,
			Skipped:         question.Answer.Skipped,
			Text:            question.Answer.Text,
			Value:           question.Answer.Value,
		}
		if answer.OptionIds == nil {
			answer.OptionIds = []string{}
		}

		out.Answer = &answer
	}

	return out
}

func decodeSteps(raw json.RawMessage) []map[string]any {
	if len(raw) == 0 {
		return []map[string]any{}
	}

	var steps []map[string]any
	if err := json.Unmarshal(raw, &steps); err != nil || steps == nil {
		return []map[string]any{}
	}

	return steps
}

func (s *Server) captureJSON(c fiber.Ctx, cap captures.Capture) (apitypes.Capture, error) {
	byCapture, err := s.attachmentsByCapture(c, []uuid.UUID{cap.ID})
	if err != nil {
		return apitypes.Capture{}, err
	}

	return toAPICapture(cap, byCapture[cap.ID]), nil
}

func (s *Server) attachmentsByCapture(c fiber.Ctx, ids []uuid.UUID) (map[uuid.UUID][]apitypes.AttachmentMeta, error) {
	out := make(map[uuid.UUID][]apitypes.AttachmentMeta, len(ids))
	if s.attachments == nil || len(ids) == 0 {
		return out, nil
	}

	items, err := s.attachments.ListByCaptureIDs(c.Context(), ids)
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		out[item.CaptureID] = append(out[item.CaptureID], toAPIAttachment(item))
	}

	return out, nil
}

func toAPICapture(cap captures.Capture, atts []apitypes.AttachmentMeta) apitypes.Capture {
	out := apitypes.Capture{
		Body:             cap.Body,
		CapturedAt:       cap.CapturedAt,
		CapturedTz:       cap.CapturedTZ,
		CreatedAt:        cap.CreatedAt,
		Id:               openapi_types.UUID(cap.ID),
		Metadata:         cap.Metadata,
		ResolvedAt:       cap.ResolvedAt,
		Source:           cap.Source,
		Status:           string(cap.Status),
		StatusReason:     cap.StatusReason,
		TranscriptSource: cap.TranscriptSource,
		Trust:            cap.Trust,
		UpdatedAt:        cap.UpdatedAt,
	}
	if cap.ParentCaptureID != nil {
		id := openapi_types.UUID(*cap.ParentCaptureID)
		out.ParentCaptureId = &id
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
		CaptureId:   openapi_types.UUID(att.CaptureID),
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
