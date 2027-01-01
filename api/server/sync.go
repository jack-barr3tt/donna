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
		case syncsvc.ThreadRecord:
			syncRec := toAPIThreadSync(rec)
			if !s.threadSummaries {
				syncRec.Summary = nil
			}

			if err := item.FromThreadSyncRecord(syncRec); err != nil {
				return err
			}
		case syncsvc.MessageRecord:
			if err := item.FromMessageSyncRecord(toAPIMessageSync(rec)); err != nil {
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
		case syncsvc.QuestionRecord:
			if err := item.FromQuestionSyncRecord(toAPIQuestionSync(rec)); err != nil {
				return err
			}
		case syncsvc.QuestionAnswerRecord:
			if err := item.FromQuestionAnswerSyncRecord(toAPIQuestionAnswerSync(rec)); err != nil {
				return err
			}
		case syncsvc.MemoryRecord:
			if err := item.FromMemorySyncRecord(toAPIMemorySync(rec)); err != nil {
				return err
			}
		case syncsvc.MemoryLinkRecord:
			if err := item.FromMemoryLinkSyncRecord(toAPIMemoryLinkSync(rec)); err != nil {
				return err
			}
		case syncsvc.FollowupRecord:
			if err := item.FromFollowupSyncRecord(toAPIFollowupSync(rec)); err != nil {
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

func toAPIThreadSync(rec syncsvc.ThreadRecord) apitypes.ThreadSyncRecord {
	out := apitypes.ThreadSyncRecord{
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
		Summary:          rec.Summary,
		TranscriptSource: rec.TranscriptSource,
		Trust:            rec.Trust,
		Type:             apitypes.ThreadSyncRecordTypeThread,
		UpdatedAt:        rec.UpdatedAt,
	}
	if rec.ParentThreadID != nil {
		id := openapi_types.UUID(*rec.ParentThreadID)
		out.ParentThreadId = &id
	}

	if out.Metadata == nil {
		out.Metadata = map[string]any{}
	}

	return out
}

func toAPIMessageSync(rec syncsvc.MessageRecord) apitypes.MessageSyncRecord {
	return apitypes.MessageSyncRecord{
		Body:      rec.Body,
		CreatedAt: rec.CreatedAt,
		DeletedAt: rec.DeletedAt,
		Id:        openapi_types.UUID(rec.ID),
		Role:      apitypes.MessageSyncRecordRole(rec.Role),
		Seq:       rec.Seq,
		ThreadId:  openapi_types.UUID(rec.ThreadID),
		Type:      apitypes.MessageSyncRecordTypeMessage,
	}
}

func toAPIAttachmentSync(rec syncsvc.AttachmentRecord) apitypes.AttachmentSyncRecord {
	out := apitypes.AttachmentSyncRecord{
		Bytes:       rec.Bytes,
		ThreadId:    openapi_types.UUID(rec.ThreadID),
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

	return out
}

func toAPIAgentRunSync(rec syncsvc.AgentRunRecord) apitypes.AgentRunSyncRecord {
	out := apitypes.AgentRunSyncRecord{
		ThreadId:      openapi_types.UUID(rec.ThreadID),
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

	return out
}

func toAPIPlanSync(rec syncsvc.PlanRecord) apitypes.PlanSyncRecord {
	return apitypes.PlanSyncRecord{
		ThreadId:  openapi_types.UUID(rec.ThreadID),
		CreatedAt: rec.CreatedAt,
		DeletedAt: rec.DeletedAt,
		Id:        openapi_types.UUID(rec.ID),
		MessageId: openapi_types.UUID(rec.MessageID),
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
		ThreadId:     openapi_types.UUID(rec.ThreadID),
		CreatedAt:    rec.CreatedAt,
		DecidedAt:    rec.DecidedAt,
		DecidedBy:    rec.DecidedBy,
		DeletedAt:    rec.DeletedAt,
		Error:        rec.Error,
		ExecutedAt:   rec.ExecutedAt,
		Id:           openapi_types.UUID(rec.ID),
		PlanId:       openapi_types.UUID(rec.PlanID),
		Position:     rec.Position,
		RunId:        openapi_types.UUID(rec.RunID),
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

func toAPIQuestionSync(rec syncsvc.QuestionRecord) apitypes.QuestionSyncRecord {
	out := apitypes.QuestionSyncRecord{
		ThreadId:  openapi_types.UUID(rec.ThreadID),
		CreatedAt: rec.CreatedAt,
		DeletedAt: rec.DeletedAt,
		Id:        openapi_types.UUID(rec.ID),
		Kind:      rec.Kind,
		MessageId: openapi_types.UUID(rec.MessageID),
		Position:  rec.Position,
		Prompt:    rec.Prompt,
		Seq:       rec.Seq,
		Status:    rec.Status,
		Type:      apitypes.QuestionSyncRecordTypeQuestion,
		UpdatedAt: rec.UpdatedAt,
	}
	if rec.RunID != nil {
		id := openapi_types.UUID(*rec.RunID)
		out.RunId = &id
	}

	if len(rec.Options) > 0 {
		options := make([]apitypes.QuestionOption, 0, len(rec.Options))
		for _, option := range rec.Options {
			item := apitypes.QuestionOption{Id: option.ID, Label: option.Label}
			if option.URL != "" {
				url := option.URL
				item.Url = &url
			}

			options = append(options, item)
		}

		out.Options = &options
	}

	return out
}

func toAPIQuestionAnswerSync(rec syncsvc.QuestionAnswerRecord) apitypes.QuestionAnswerSyncRecord {
	ids := rec.OptionIDs
	if ids == nil {
		ids = []string{}
	}

	return apitypes.QuestionAnswerSyncRecord{
		AnsweredAt: rec.AnsweredAt,
		QuestionId: openapi_types.UUID(rec.QuestionID),
		DeletedAt:  rec.DeletedAt,
		Id:         openapi_types.UUID(rec.ID),
		OptionIds:  ids,
		ReceivedAt: rec.ReceivedAt,
		Seq:        rec.Seq,
		Skipped:    rec.Skipped,
		Text:       rec.Text,
		Type:       apitypes.QuestionAnswerSyncRecordTypeQuestionAnswer,
		Value:      rec.Value,
	}
}

func toAPIMemorySync(rec syncsvc.MemoryRecord) apitypes.MemorySyncRecord {
	tags := rec.Tags
	if tags == nil {
		tags = []string{}
	}

	out := apitypes.MemorySyncRecord{
		ClientTime: rec.ClientTime,
		Content:    rec.Content,
		CreatedAt:  rec.CreatedAt,
		DeletedAt:  rec.DeletedAt,
		Id:         openapi_types.UUID(rec.ID),
		LastUsedAt: rec.LastUsedAt,
		Seq:        rec.Seq,
		Tags:       tags,
		Type:       apitypes.MemorySyncRecordTypeMemory,
		UpdatedAt:  rec.UpdatedAt,
		UseCount:   rec.UseCount,
	}
	if rec.SourceThreadID != nil {
		id := openapi_types.UUID(*rec.SourceThreadID)
		out.SourceThreadId = &id
	}

	return out
}

func toAPIMemoryLinkSync(rec syncsvc.MemoryLinkRecord) apitypes.MemoryLinkSyncRecord {
	return apitypes.MemoryLinkSyncRecord{
		CreatedAt: rec.CreatedAt,
		DeletedAt: rec.DeletedAt,
		FromId:    openapi_types.UUID(rec.FromID),
		Id:        openapi_types.UUID(rec.ID),
		Relation:  rec.Relation,
		Seq:       rec.Seq,
		ToId:      openapi_types.UUID(rec.ToID),
		Type:      apitypes.MemoryLink,
		UpdatedAt: rec.UpdatedAt,
	}
}

func toAPIFollowupSync(rec syncsvc.FollowupRecord) apitypes.FollowupSyncRecord {
	out := apitypes.FollowupSyncRecord{
		CallId:         openapi_types.UUID(rec.CallID),
		ChainDepth:     rec.ChainDepth,
		CreatedAt:      rec.CreatedAt,
		DeletedAt:      rec.DeletedAt,
		Id:             openapi_types.UUID(rec.ID),
		Instruction:    rec.Instruction,
		ParentThreadId: openapi_types.UUID(rec.ParentThreadID),
		RunAt:          rec.RunAt,
		Seq:            rec.Seq,
		Status:         rec.Status,
		Type:           apitypes.FollowupSyncRecordTypeFollowup,
		UpdatedAt:      rec.UpdatedAt,
	}
	if rec.ThreadID != nil {
		id := openapi_types.UUID(*rec.ThreadID)
		out.ThreadId = &id
	}

	return out
}
