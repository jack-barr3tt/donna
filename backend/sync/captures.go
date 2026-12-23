package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/captures"
)

// CaptureRecord is a capture row as returned by pull, including tombstones.
type CaptureRecord struct {
	Type             string         `json:"type"`
	ID               uuid.UUID      `json:"id"`
	Source           string         `json:"source"`
	Body             string         `json:"body"`
	TranscriptSource *string        `json:"transcript_source"`
	CapturedAt       time.Time      `json:"captured_at"`
	CapturedTZ       string         `json:"captured_tz"`
	Metadata         map[string]any `json:"metadata"`
	Trust            string         `json:"trust"`
	ParentCaptureID  *uuid.UUID     `json:"parent_capture_id"`
	Status           string         `json:"status"`
	StatusReason     *string        `json:"status_reason"`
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

type requeuePayload struct {
	ID   uuid.UUID `json:"id"`
	Note string    `json:"note"`
}

// RegisterCaptures adds phase 1 capture ops and the captures pull source.
func RegisterCaptures(r *Registry, svc *captures.Service) {
	r.RegisterOp("capture.create", createHandler(svc))
	r.RegisterOp("capture.transcript", transcriptHandler(svc))
	r.RegisterOp("capture.dismiss", dismissHandler(svc))
	r.RegisterOp("capture.requeue", requeueHandler(svc))
	r.RegisterPull(pullCaptures)
}

func createHandler(svc *captures.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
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

		in := captures.CreateInput{
			ID:               p.ID,
			Source:           p.Source,
			Body:             p.Body,
			TranscriptSource: p.TranscriptSource,
			CapturedAt:       p.CapturedAt,
			CapturedTZ:       p.CapturedTZ,
			Metadata:         p.Metadata,
			Trust:            "trusted",
		}

		for _, att := range atts {
			if att.Kind == "" || att.ContentType == "" {
				return Rejected(ReasonValidation), nil
			}

			in.Attachments = append(in.Attachments, captures.Attachment{
				ID:          att.ID,
				Kind:        att.Kind,
				ContentType: att.ContentType,
			})
		}

		if _, _, err := svc.CreateTx(ctx, tx, in); err != nil {
			return mapCaptureErr(err)
		}

		return Applied(), nil
	}
}

func transcriptHandler(svc *captures.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p transcriptPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.SetTranscriptTx(ctx, tx, p.ID, p.Body, p.TranscriptSource); err != nil {
			return mapCaptureErr(err)
		}

		return Applied(), nil
	}
}

func dismissHandler(svc *captures.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p idPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.DismissTx(ctx, tx, p.ID); err != nil {
			return mapCaptureErr(err)
		}

		return Applied(), nil
	}
}

func requeueHandler(svc *captures.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p requeuePayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.RequeueTx(ctx, tx, p.ID, p.Note); err != nil {
			return mapCaptureErr(err)
		}

		return Applied(), nil
	}
}

func mapCaptureErr(err error) (Result, error) {
	switch {
	case errors.Is(err, captures.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, captures.ErrIllegalTransition):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, captures.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}

func pullCaptures(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, source, body, transcript_source, captured_at, captured_tz, metadata,
		       trust, parent_capture_id, status, status_reason, resolved_at,
		       created_at, updated_at, seq, deleted_at
		FROM captures
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull captures: %w", err)
	}
	defer rows.Close()

	var out []Record

	for rows.Next() {
		var (
			rec  CaptureRecord
			meta []byte
		)
		if err := rows.Scan(
			&rec.ID, &rec.Source, &rec.Body, &rec.TranscriptSource, &rec.CapturedAt, &rec.CapturedTZ, &meta,
			&rec.Trust, &rec.ParentCaptureID, &rec.Status, &rec.StatusReason, &rec.ResolvedAt,
			&rec.CreatedAt, &rec.UpdatedAt, &rec.Seq, &rec.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan capture: %w", err)
		}

		rec.Type = "capture"
		if len(meta) > 0 {
			if err := json.Unmarshal(meta, &rec.Metadata); err != nil {
				return nil, fmt.Errorf("decode metadata: %w", err)
			}
		}

		if rec.Metadata == nil {
			rec.Metadata = map[string]any{}
		}

		out = append(out, Record{Seq: rec.Seq, Body: rec})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pull captures: %w", err)
	}

	return out, nil
}
