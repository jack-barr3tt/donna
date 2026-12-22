package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

// SyncPush applies a batch of client ops.
func (s *Server) SyncPush(c fiber.Ctx) error {
	var req SyncPushRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}
	ops := make([]syncsvc.Op, 0, len(req.Ops))
	for _, item := range req.Ops {
		payload, err := json.Marshal(item.Payload)
		if err != nil {
			return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
		}
		ops = append(ops, syncsvc.Op{
			OpID:       uuid.UUID(item.OpId),
			Type:       item.Type,
			ClientTime: item.ClientTime.UTC().Format("2006-01-02T15:04:05Z07:00"),
			Payload:    payload,
		})
	}
	results, err := s.sync.Push(c.Context(), ops)
	if err != nil {
		if errors.Is(err, syncsvc.ErrBatchTooLarge) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}
		return err
	}
	out := SyncPushResponse{Results: make([]SyncOpResult, 0, len(results))}
	for _, res := range results {
		out.Results = append(out.Results, toAPIOpResult(res))
	}
	return c.Status(http.StatusOK).JSON(out)
}

// SyncPull returns a page of records after since.
func (s *Server) SyncPull(c fiber.Ctx, params SyncPullParams) error {
	var since int64
	if params.Since != nil {
		since = *params.Since
	}
	limit := 0
	if params.Limit != nil {
		limit = *params.Limit
	}
	page, err := s.sync.Pull(c.Context(), since, limit)
	if err != nil {
		return err
	}
	records := make([]SyncRecord, 0, len(page.Records))
	for _, raw := range page.Records {
		var item SyncRecord
		switch rec := raw.(type) {
		case syncsvc.CaptureRecord:
			if err := item.FromCaptureSyncRecord(toAPICaptureSync(rec)); err != nil {
				return err
			}
		case syncsvc.AttachmentRecord:
			if err := item.FromAttachmentSyncRecord(toAPIAttachmentSync(rec)); err != nil {
				return err
			}
		case syncsvc.TriageRunRecord:
			if err := item.FromTriageRunSyncRecord(toAPITriageRunSync(rec)); err != nil {
				return err
			}
		case syncsvc.ActionRecord:
			if err := item.FromActionSyncRecord(toAPIActionSync(rec)); err != nil {
				return err
			}
		default:
			return fiber.NewError(http.StatusInternalServerError, "internal server error")
		}
		records = append(records, item)
	}
	return c.Status(http.StatusOK).JSON(SyncPullResponse{
		HasMore: page.HasMore,
		Next:    page.Next,
		Records: records,
	})
}

func toAPIOpResult(res syncsvc.OpResult) SyncOpResult {
	out := SyncOpResult{
		OpId:   openapi_types.UUID(res.OpID),
		Status: SyncOpResultStatus(res.Status),
	}
	if res.Reason != "" {
		reason := SyncOpResultReason(res.Reason)
		out.Reason = &reason
	}
	if res.Original != nil {
		stored := SyncStoredResult{Status: SyncStoredResultStatus(res.Original.Status)}
		if res.Original.Reason != "" {
			reason := SyncStoredResultReason(res.Original.Reason)
			stored.Reason = &reason
		}
		out.Result = &stored
	}
	return out
}

func toAPICaptureSync(rec syncsvc.CaptureRecord) CaptureSyncRecord {
	out := CaptureSyncRecord{
		Body:             rec.Body,
		CapturedAt:       rec.CapturedAt,
		CapturedTz:       rec.CapturedTZ,
		CreatedAt:        rec.CreatedAt,
		DeletedAt:        rec.DeletedAt,
		Id:               openapi_types.UUID(rec.ID),
		Metadata:         rec.Metadata,
		ResolvedAt:       rec.ResolvedAt,
		Seq:              rec.Seq,
		Source:           rec.Source,
		Status:           rec.Status,
		StatusReason:     rec.StatusReason,
		TranscriptSource: rec.TranscriptSource,
		Trust:            rec.Trust,
		Type:             CaptureSyncRecordTypeCapture,
		UpdatedAt:        rec.UpdatedAt,
	}
	if rec.ParentCaptureID != nil {
		id := openapi_types.UUID(*rec.ParentCaptureID)
		out.ParentCaptureId = &id
	}
	if out.Metadata == nil {
		out.Metadata = map[string]any{}
	}
	return out
}

func toAPIAttachmentSync(rec syncsvc.AttachmentRecord) AttachmentSyncRecord {
	return AttachmentSyncRecord{
		Bytes:       rec.Bytes,
		CaptureId:   openapi_types.UUID(rec.CaptureID),
		ContentType: rec.ContentType,
		DeletedAt:   rec.DeletedAt,
		Height:      rec.Height,
		Id:          openapi_types.UUID(rec.ID),
		Kind:        AttachmentSyncRecordKind(rec.Kind),
		PurgedAt:    rec.PurgedAt,
		Seq:         rec.Seq,
		Sha256:      rec.SHA256,
		Type:        Attachment,
		UploadedAt:  rec.UploadedAt,
		Width:       rec.Width,
	}
}

func toAPITriageRunSync(rec syncsvc.TriageRunRecord) TriageRunSyncRecord {
	return TriageRunSyncRecord{
		CaptureId:     openapi_types.UUID(rec.CaptureID),
		CreatedAt:     rec.CreatedAt,
		DeletedAt:     rec.DeletedAt,
		Id:            openapi_types.UUID(rec.ID),
		LatencyMs:     rec.LatencyMS,
		Model:         rec.Model,
		Outcome:       rec.Outcome,
		PromptName:    rec.PromptName,
		PromptVersion: rec.PromptVersion,
		Round:         rec.Round,
		Seq:           rec.Seq,
		Trigger:       rec.Trigger,
		Type:          "triage_run",
	}
}

func toAPIActionSync(rec syncsvc.ActionRecord) ActionSyncRecord {
	deps := make([]openapi_types.UUID, 0, len(rec.DependsOn))
	for _, id := range rec.DependsOn {
		deps = append(deps, openapi_types.UUID(id))
	}
	params := rec.Params
	if params == nil {
		params = map[string]any{}
	}
	display := ActionDisplay{}
	if rec.Display != nil {
		if title, ok := rec.Display["title"].(string); ok {
			display.Title = title
		}
		if subtitle, ok := rec.Display["subtitle"].(string); ok && subtitle != "" {
			display.Subtitle = &subtitle
		}
		if link, ok := rec.Display["link"].(string); ok && link != "" {
			display.Link = &link
		}
		if icon, ok := rec.Display["icon"].(string); ok && icon != "" {
			display.Icon = &icon
		}
	}
	out := ActionSyncRecord{
		ActionType:   rec.ActionType,
		ApprovalMode: rec.ApprovalMode,
		CaptureId:    openapi_types.UUID(rec.CaptureID),
		Confidence:   float32(rec.Confidence),
		CreatedAt:    rec.CreatedAt,
		DeletedAt:    rec.DeletedAt,
		DependsOn:    deps,
		Display:      display,
		Error:        rec.Error,
		ExecutedAt:   rec.ExecutedAt,
		Id:           openapi_types.UUID(rec.ID),
		Params:       params,
		Rationale:    rec.Rationale,
		Seq:          rec.Seq,
		Status:       rec.Status,
		TriageRunId:  openapi_types.UUID(rec.TriageRunID),
		Type:         "action",
		UndoneAt:     rec.UndoneAt,
		UpdatedAt:    rec.UpdatedAt,
	}
	if rec.ExternalRef != nil {
		ref := rec.ExternalRef
		out.ExternalRef = &ref
	}
	if rec.Undo != nil {
		undo := rec.Undo
		out.Undo = &undo
	}
	return out
}
