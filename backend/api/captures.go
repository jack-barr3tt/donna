package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/triage"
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
	out := make([]Capture, 0, len(caps))
	for _, cap := range caps {
		out = append(out, toAPICapture(cap, byCapture[cap.ID]))
	}
	return c.Status(http.StatusOK).JSON(out)
}

// CreateCapture inserts a capture or returns the existing one for the same ID.
func (s *Server) CreateCapture(c fiber.Ctx) error {
	var req CreateCaptureRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}
	in := captures.CreateInput{
		Source:     req.Source,
		CapturedAt: req.CapturedAt,
		CapturedTZ: req.CapturedTz,
		Trust:      "trusted",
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

func (s *Server) captureDetail(c fiber.Ctx, cap Capture) (CaptureDetail, error) {
	detail := CaptureDetail{
		Attachments:      cap.Attachments,
		Body:             cap.Body,
		CapturedAt:       cap.CapturedAt,
		CapturedTz:       cap.CapturedTz,
		CreatedAt:        cap.CreatedAt,
		Id:               cap.Id,
		Metadata:         cap.Metadata,
		ParentCaptureId:  cap.ParentCaptureId,
		ResolvedAt:       cap.ResolvedAt,
		Rounds:           []TriageRound{},
		Source:           cap.Source,
		Status:           cap.Status,
		StatusReason:     cap.StatusReason,
		TranscriptSource: cap.TranscriptSource,
		Trust:            cap.Trust,
		UpdatedAt:        cap.UpdatedAt,
	}
	if s.triage == nil {
		return detail, nil
	}
	id := uuid.UUID(cap.Id)
	runs, err := s.triage.RunsByCapture(c.Context(), id)
	if err != nil {
		return CaptureDetail{}, err
	}
	actions, err := s.triage.ActionsByCapture(c.Context(), id)
	if err != nil {
		return CaptureDetail{}, err
	}
	byRun := make(map[uuid.UUID][]Action, len(runs))
	for _, action := range actions {
		byRun[action.TriageRunID] = append(byRun[action.TriageRunID], toAPIAction(action))
	}
	for _, run := range runs {
		detail.Rounds = append(detail.Rounds, toAPIRound(run, byRun[run.ID]))
	}
	return detail, nil
}

func toAPIRound(run triage.Run, actions []Action) TriageRound {
	if actions == nil {
		actions = []Action{}
	}
	out := TriageRound{
		Actions:   actions,
		CaptureId: openapi_types.UUID(run.CaptureID),
		CreatedAt: run.CreatedAt,
		Id:        openapi_types.UUID(run.ID),
		Round:     run.Round,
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
	if run.PromptName != "" {
		name := run.PromptName
		out.PromptName = &name
	}
	if run.PromptVersion != "" {
		version := run.PromptVersion
		out.PromptVersion = &version
	}
	if len(run.Plan) > 0 {
		var plan map[string]any
		if err := json.Unmarshal(run.Plan, &plan); err == nil {
			out.Plan = &plan
		}
	}
	if len(run.ValidationErrors) > 0 {
		var errs []string
		if err := json.Unmarshal(run.ValidationErrors, &errs); err == nil {
			out.ValidationErrors = &errs
		}
	}
	return out
}

func toAPIAction(action triage.Action) Action {
	deps := make([]openapi_types.UUID, 0, len(action.DependsOn))
	for _, id := range action.DependsOn {
		deps = append(deps, openapi_types.UUID(id))
	}
	params := map[string]any{}
	if len(action.Params) > 0 {
		_ = json.Unmarshal(action.Params, &params)
	}
	out := Action{
		ApprovalMode: ActionApprovalMode(action.ApprovalMode),
		CaptureId:    openapi_types.UUID(action.CaptureID),
		Confidence:   float32(action.Confidence),
		CreatedAt:    action.CreatedAt,
		DependsOn:    deps,
		Display:      toAPIDisplay(action.Display.Title, action.Display.Subtitle, action.Display.Link, action.Display.Icon),
		Error:        action.Error,
		ExecutedAt:   action.ExecutedAt,
		Id:           openapi_types.UUID(action.ID),
		Params:       params,
		Rationale:    action.Rationale,
		Status:       action.Status,
		TriageRunId:  openapi_types.UUID(action.TriageRunID),
		Type:         action.Type,
		UndoneAt:     action.UndoneAt,
		UpdatedAt:    action.UpdatedAt,
	}
	if ref := rawObject(action.ExternalRef); ref != nil {
		out.ExternalRef = &ref
	}
	if undo := rawObject(action.Undo); undo != nil {
		out.Undo = &undo
	}
	return out
}

func toAPIDisplay(title, subtitle, link, icon string) ActionDisplay {
	out := ActionDisplay{Title: title}
	if subtitle != "" {
		out.Subtitle = &subtitle
	}
	if link != "" {
		out.Link = &link
	}
	if icon != "" {
		out.Icon = &icon
	}
	return out
}

func rawObject(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func (s *Server) captureJSON(c fiber.Ctx, cap captures.Capture) (Capture, error) {
	byCapture, err := s.attachmentsByCapture(c, []uuid.UUID{cap.ID})
	if err != nil {
		return Capture{}, err
	}
	return toAPICapture(cap, byCapture[cap.ID]), nil
}

func (s *Server) attachmentsByCapture(c fiber.Ctx, ids []uuid.UUID) (map[uuid.UUID][]AttachmentMeta, error) {
	out := make(map[uuid.UUID][]AttachmentMeta, len(ids))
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

func toAPICapture(cap captures.Capture, atts []AttachmentMeta) Capture {
	out := Capture{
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
		atts = []AttachmentMeta{}
	}
	out.Attachments = &atts
	return out
}

func toAPIAttachment(att attachments.Attachment) AttachmentMeta {
	return AttachmentMeta{
		Bytes:       att.Bytes,
		CaptureId:   openapi_types.UUID(att.CaptureID),
		ContentType: att.ContentType,
		Height:      att.Height,
		Id:          openapi_types.UUID(att.ID),
		Kind:        AttachmentMetaKind(att.Kind),
		PurgedAt:    att.PurgedAt,
		Sha256:      att.SHA256,
		UploadedAt:  att.UploadedAt,
		Width:       att.Width,
	}
}
