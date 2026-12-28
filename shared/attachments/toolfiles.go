package attachments

import (
	"context"
	"io"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/tools"
)

// LookupAttachment returns metadata for an MCP file argument.
func (s *Service) LookupAttachment(ctx context.Context, id uuid.UUID) (tools.ThreadFile, error) {
	att, err := s.Get(ctx, id)
	if err != nil {
		return tools.ThreadFile{}, err
	}

	file := tools.ThreadFile{
		ID:        att.ID.String(),
		ThreadID: att.ThreadID.String(),
		Name:      att.ID.String(),
		MIMEType:  att.ContentType,
		Purged:    att.PurgedAt != nil,
		Uploaded:  att.UploadedAt != nil && att.PurgedAt == nil,
	}
	if att.Bytes != nil {
		file.Size = *att.Bytes
	}

	if att.SHA256 != nil {
		file.SHA256 = *att.SHA256
	}

	return file, nil
}

// OpenAttachment opens the stored bytes for an MCP file argument.
func (s *Service) OpenAttachment(ctx context.Context, id uuid.UUID) (io.ReadCloser, error) {
	_, body, err := s.Open(ctx, id)
	return body, err
}
