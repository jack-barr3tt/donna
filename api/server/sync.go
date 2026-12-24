package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
)

// SyncPush applies a batch of client ops.
func (s *Server) SyncPush(c fiber.Ctx) error {
	var req apitypes.SyncPushRequest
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

	out := apitypes.SyncPushResponse{Results: make([]apitypes.SyncOpResult, 0, len(results))}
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

	records := make([]apitypes.SyncRecord, 0, len(page.Records))
	for _, raw := range page.Records {
		var item apitypes.SyncRecord

		switch rec := raw.(type) {
		case syncsvc.CaptureRecord:
			if err := item.FromCaptureSyncRecord(toAPICaptureSync(rec)); err != nil {
				return err
			}
		case syncsvc.AttachmentRecord:
			if err := item.FromAttachmentSyncRecord(toAPIAttachmentSync(rec)); err != nil {
				return err
			}
		case syncsvc.AgentRunRecord:
			if err := item.FromAgentRunSyncRecord(toAPIAgentRunSync(rec)); err != nil {
				return err
			}
		case syncsvc.PlanRecord:
			if err := item.FromPlanSyncRecord(toAPIPlanSync(rec)); err != nil {
				return err
			}
		case syncsvc.ToolCallRecord:
			if err := item.FromToolCallSyncRecord(toAPIToolCallSync(rec)); err != nil {
				return err
			}
		default:
			return fiber.NewError(http.StatusInternalServerError, "internal server error")
		}

		records = append(records, item)
	}

	return c.Status(http.StatusOK).JSON(apitypes.SyncPullResponse{
		HasMore: page.HasMore,
		Next:    page.Next,
		Records: records,
	})
}

func toAPIOpResult(res syncsvc.OpResult) apitypes.SyncOpResult {
	out := apitypes.SyncOpResult{
		OpId:   openapi_types.UUID(res.OpID),
		Status: apitypes.SyncOpResultStatus(res.Status),
	}
	if res.Reason != "" {
		reason := apitypes.SyncOpResultReason(res.Reason)
		out.Reason = &reason
	}

	if res.Original != nil {
		stored := apitypes.SyncStoredResult{Status: apitypes.SyncStoredResultStatus(res.Original.Status)}
		if res.Original.Reason != "" {
			reason := apitypes.SyncStoredResultReason(res.Original.Reason)
			stored.Reason = &reason
		}

		out.Result = &stored
	}

	return out
}

func toAPICaptureSync(rec syncsvc.CaptureRecord) apitypes.CaptureSyncRecord {
	out := apitypes.CaptureSyncRecord{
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
		Type:             apitypes.CaptureSyncRecordTypeCapture,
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

func toAPIAttachmentSync(rec syncsvc.AttachmentRecord) apitypes.AttachmentSyncRecord {
	return apitypes.AttachmentSyncRecord{
		Bytes:       rec.Bytes,
		CaptureId:   openapi_types.UUID(rec.CaptureID),
		ContentType: rec.ContentType,
		DeletedAt:   rec.DeletedAt,
		Height:      rec.Height,
		Id:          openapi_types.UUID(rec.ID),
		Kind:        apitypes.AttachmentSyncRecordKind(rec.Kind),
		PurgedAt:    rec.PurgedAt,
		Seq:         rec.Seq,
		Sha256:      rec.SHA256,
		Type:        apitypes.Attachment,
		UploadedAt:  rec.UploadedAt,
		Width:       rec.Width,
	}
}

func toAPIAgentRunSync(rec syncsvc.AgentRunRecord) apitypes.AgentRunSyncRecord {
	out := apitypes.AgentRunSyncRecord{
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
		Summary:       rec.Summary,
		Tainted:       rec.Tainted,
		Trigger:       rec.Trigger,
		Type:          apitypes.AgentRun,
	}
	if rec.UndoCallID != nil {
		id := openapi_types.UUID(*rec.UndoCallID)
		out.UndoCallId = &id
	}

	return out
}

func toAPIPlanSync(rec syncsvc.PlanRecord) apitypes.PlanSyncRecord {
	return apitypes.PlanSyncRecord{
		CaptureId: openapi_types.UUID(rec.CaptureID),
		CreatedAt: rec.CreatedAt,
		DeletedAt: rec.DeletedAt,
		Id:        openapi_types.UUID(rec.ID),
		RunId:     openapi_types.UUID(rec.RunID),
		Seq:       rec.Seq,
		Status:    rec.Status,
		Summary:   rec.Summary,
		Type:      apitypes.PlanSyncRecordTypePlan,
		UpdatedAt: rec.UpdatedAt,
	}
}

func toAPIToolCallSync(rec syncsvc.ToolCallRecord) apitypes.ToolCallSyncRecord {
	args := rec.Arguments
	if args == nil {
		args = map[string]any{}
	}

	return apitypes.ToolCallSyncRecord{
		Arguments:    args,
		CaptureId:    openapi_types.UUID(rec.CaptureID),
		CreatedAt:    rec.CreatedAt,
		DecidedAt:    rec.DecidedAt,
		DecidedBy:    rec.DecidedBy,
		DeletedAt:    rec.DeletedAt,
		Error:        rec.Error,
		ExecutedAt:   rec.ExecutedAt,
		Id:           openapi_types.UUID(rec.ID),
		PlanId:       openapi_types.UUID(rec.PlanID),
		Position:     rec.Position,
		RejectReason: rec.RejectReason,
		Result:       rec.Result,
		Seq:          rec.Seq,
		Server:       rec.Server,
		Status:       rec.Status,
		Summary:      rec.Summary,
		Tool:         rec.Tool,
		Type:         apitypes.ToolCallSyncRecordTypeToolCall,
		UpdatedAt:    rec.UpdatedAt,
	}
}
