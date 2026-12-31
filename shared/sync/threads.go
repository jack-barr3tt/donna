package sync

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

// ThreadRecord is a thread row as returned by pull, including tombstones.
type ThreadRecord struct {
	Type             string         `json:"type"`
	ID               uuid.UUID      `json:"id"`
	Source           string         `json:"source"`
	Body             string         `json:"body"`
	TranscriptSource *string        `json:"transcript_source"`
	CapturedAt       time.Time      `json:"captured_at"`
	CapturedTZ       string         `json:"captured_tz"`
	Metadata         map[string]any `json:"metadata"`
	Trust            string         `json:"trust"`
	ParentThreadID   *uuid.UUID     `json:"parent_thread_id"`
	Status           string         `json:"status"`
	StatusReason     *string        `json:"status_reason"`
	Summary          *string        `json:"summary"`
	ResolvedAt       *time.Time     `json:"resolved_at"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	Seq              int64          `json:"seq"`
	DeletedAt        *time.Time     `json:"deleted_at"`
}

type createPayload struct {
	ID               uuid.UUID           `json:"id"`
	Source           string              `json:"source"`
	Body             string              `json:"body"`
	TranscriptSource *string             `json:"transcript_source"`
	CapturedAt       time.Time           `json:"captured_at"`
	CapturedTZ       string              `json:"captured_tz"`
	Metadata         map[string]any      `json:"metadata"`
	Trust            string              `json:"trust"`
	Attachments      []attachmentPayload `json:"attachments"`
	AttachmentIDs    []attachmentPayload `json:"attachment_ids"`
}

type attachmentPayload struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	ContentType string    `json:"content_type"`
}

func (p *attachmentPayload) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var id uuid.UUID
		if err := json.Unmarshal(data, &id); err != nil {
			return err
		}

		p.ID = id

		return nil
	}

	type raw attachmentPayload

	var v raw
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}

	*p = attachmentPayload(v)

	return nil
}

type transcriptPayload struct {
	ID               uuid.UUID `json:"id"`
	Body             string    `json:"body"`
	TranscriptSource string    `json:"transcript_source"`
}

type idPayload struct {
	ID uuid.UUID `json:"id"`
}

type replyPayload struct {
	ID   uuid.UUID `json:"id"`
	Note string    `json:"note"`
}

// RegisterThreads adds thread ops and the threads pull source.
func RegisterThreads(r *Registry, svc *threads.Service) {
	r.RegisterOp("thread.create", createHandler(svc))
	r.RegisterOp("thread.transcript", transcriptHandler(svc))
	r.RegisterOp("thread.dismiss", dismissHandler(svc))
	r.RegisterOp("thread.reply", replyHandler(svc))
	r.RegisterPull(pullThreads)
}

func createHandler(svc *threads.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p createPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		atts := p.Attachments
		if len(atts) == 0 {
			atts = p.AttachmentIDs
		}

		in := threads.CreateInput{
			ID:               p.ID,
			Source:           p.Source,
			Body:             p.Body,
			TranscriptSource: p.TranscriptSource,
			CapturedAt:       p.CapturedAt,
			CapturedTZ:       p.CapturedTZ,
			Metadata:         p.Metadata,
			Trust:            p.Trust,
		}

		for _, att := range atts {
			if att.Kind == "" || att.ContentType == "" {
				return Rejected(ReasonValidation), nil
			}

			in.Attachments = append(in.Attachments, threads.Attachment{
				ID:          att.ID,
				Kind:        att.Kind,
				ContentType: att.ContentType,
			})
		}

		if _, _, err := svc.Using(st).Create(ctx, in); err != nil {
			return mapThreadErr(err)
		}

		return Applied(), nil
	}
}

func transcriptHandler(svc *threads.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p transcriptPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).SetTranscript(ctx, p.ID, p.Body, p.TranscriptSource); err != nil {
			return mapThreadErr(err)
		}

		return Applied(), nil
	}
}

func dismissHandler(svc *threads.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p idPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Dismiss(ctx, p.ID); err != nil {
			return mapThreadErr(err)
		}

		return Applied(), nil
	}
}

func replyHandler(svc *threads.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p replyPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Reply(ctx, p.ID, p.Note); err != nil {
			return mapThreadErr(err)
		}

		return Applied(), nil
	}
}

func mapThreadErr(err error) (Result, error) {
	switch {
	case errors.Is(err, threads.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, threads.ErrIllegalTransition):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, threads.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}

func pullThreads(ctx context.Context, st *store.Store, since int64, limit int) ([]Record, error) {
	rows, err := st.PullThreads(ctx, since, limit)
	if err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		rec := ThreadRecord{
			Type: "thread", ID: row.ID, Source: row.Source, Body: row.Body,
			TranscriptSource: row.TranscriptSource, CapturedAt: row.CapturedAt, CapturedTZ: row.CapturedTZ,
			Metadata: row.Metadata, Trust: row.Trust, ParentThreadID: row.ParentThreadID,
			Status: row.Status, StatusReason: row.StatusReason, Summary: row.Summary, ResolvedAt: row.ResolvedAt,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Seq: row.Seq, DeletedAt: row.DeletedAt,
		}
		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	return out, nil
}
